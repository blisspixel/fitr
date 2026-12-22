package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/strictjson"
)

type decodingOptions struct {
	live           bool
	endpoint       string
	artifact       string
	digest         string
	buildDigest    string
	ctxTokens      int
	numPredict     int
	repeats        int
	seed           uint64
	grammarSupport string
	planOut        string
	out            string
	mode           string
}

type preparedDecodingTask struct {
	plan   experiment.DecodingTaskPlan
	inst   eval.Instance
	schema map[string]any
	prompt string
	ids    []int
}

var decodingFenceRe = regexp.MustCompile("(?s)^```(?:[a-zA-Z0-9_+-]*)\\n(.*?)```$")

func runExperimentDecoding(ctx context.Context, args []string) int {
	opts, code, ok := parseDecodingFlags(args)
	if !ok {
		return code
	}
	if opts.live {
		return runLiveDecoding(ctx, opts)
	}
	if opts.endpoint != "" || opts.out != "" {
		errPrint("--endpoint and --out require --live", "", "add --live or use --plan-out for an offline plan")
		return exitUsage
	}
	return offlineDecodingPlan(opts)
}

func parseDecodingFlags(args []string) (decodingOptions, int, bool) {
	fs := commandFlags("experiment decoding")
	var opts decodingOptions
	fs.BoolVar(&opts.live, "live", false, "measure a local llama-server with unconstrained and json_schema generation")
	fs.StringVar(&opts.endpoint, "endpoint", "", "literal loopback llama-server URL")
	fs.StringVar(&opts.artifact, "artifact", "", "local model file reported by the server")
	fs.StringVar(&opts.digest, "digest", "", "declared artifact SHA-256 digest for offline planning")
	fs.StringVar(&opts.buildDigest, "build-digest", "", "declared server build SHA-256 digest for offline planning")
	fs.IntVar(&opts.ctxTokens, "ctx", 8192, "context size in tokens")
	fs.IntVar(&opts.numPredict, "num-predict", 300, "maximum generated tokens per structured task")
	fs.IntVar(&opts.repeats, "k", 1, "repeats across JSON structured-output families (1..10)")
	fs.Uint64Var(&opts.seed, "seed", 7, "deterministic seed for task instances and cell counterbalancing")
	fs.StringVar(&opts.grammarSupport, "grammar-support", experiment.GrammarSupportSupported, "offline plan grammar support: supported|unsupported")
	fs.StringVar(&opts.planOut, "plan-out", "", "optional path to write sealed decoding plan JSON (mode 0600)")
	fs.StringVar(&opts.out, "out", "", "live report JSON path (mode 0600)")
	fs.StringVar(&opts.mode, "display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return opts, code, false
	}
	if fs.NArg() != 0 || !render.ValidMode(opts.mode) || opts.repeats < 1 || opts.repeats > 10 {
		errPrint("invalid decoding arguments", "",
			"fitr experiment decoding --live --endpoint URL --artifact FILE [-k 1] --out FILE")
		return opts, exitUsage, false
	}
	return opts, exitOK, true
}

func offlineDecodingPlan(opts decodingOptions) int {
	artifactDigest, err := resolveOfflineArtifactDigest(opts.artifact, opts.digest)
	if err != nil {
		errPrint("missing or invalid artifact identity", err.Error(), "pass --digest sha256:... or --artifact PATH")
		return exitUsage
	}
	if strings.TrimSpace(opts.buildDigest) == "" {
		errPrint("missing --build-digest", "", "pass --build-digest sha256:... for offline plan sealing")
		return exitUsage
	}
	spec, hashes, err := loadPromptRenderCodingSpec()
	if err != nil {
		errPrint("could not load task spec", err.Error(), "")
		return exitError
	}
	prepared, err := buildDecodingTasks(spec, opts.seed, opts.repeats)
	if err != nil {
		errPrint("could not build decoding tasks", err.Error(), "")
		return exitError
	}
	plan, err := sealDecodingPlan(strings.TrimSpace(opts.buildDigest), artifactDigest, opts.ctxTokens, opts.grammarSupport, opts.numPredict, hashes.TaskSetSHA256, opts.seed, prepared)
	if err != nil {
		errPrint("invalid decoding plan", err.Error(), "")
		return exitUsage
	}
	if err := checkUniqueNewDestinations(opts.planOut, ""); err != nil {
		errPrint("invalid output path", err.Error(), "choose a new writable file path")
		return exitUsage
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	return writeDecodingPlan(plan, render.Resolve(opts.mode))
}

func runLiveDecoding(ctx context.Context, opts decodingOptions) int {
	if strings.TrimSpace(opts.artifact) == "" || strings.TrimSpace(opts.endpoint) == "" {
		errPrint("--live requires --endpoint and --artifact", "", "pass literal loopback --endpoint and local --artifact PATH")
		return exitUsage
	}
	if err := checkUniqueNewDestinations(opts.planOut, opts.out); err != nil {
		errPrint("invalid destination path", err.Error(), "choose separate non-existing paths for --plan-out and --out")
		return exitUsage
	}
	absArtifact, err := filepath.Abs(opts.artifact)
	if err != nil {
		errPrint("invalid --artifact path", err.Error(), "")
		return exitUsage
	}
	client, err := llamaserver.NewLocalProbe(opts.endpoint)
	if err != nil {
		errPrint("invalid --endpoint", err.Error(), "use a literal loopback llama-server URL")
		return exitUsage
	}
	defer client.HTTP.CloseIdleConnections()

	return runPreparedLiveDecoding(ctx, client, absArtifact, opts)
}

func runPreparedLiveDecoding(ctx context.Context, client *llamaserver.Client, absArtifact string, opts decodingOptions) int {
	plan, prepared, identity, initialInfo, code := prepareLiveDecoding(ctx, client, absArtifact, opts)
	if code != exitOK {
		return code
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	if plan.GrammarSupport == experiment.GrammarSupportUnsupported {
		report, repErr := experiment.NewDecodingReport(plan, nil)
		if repErr != nil {
			errPrint("could not record unsupported decoding capability", repErr.Error(), "")
			return exitError
		}
		if !saveTimingJSON(strings.TrimSpace(opts.out), report) {
			return exitError
		}
		return displayDecoding(opts.mode, report)
	}
	obs, code := executeLiveDecoding(ctx, client, absArtifact, identity, initialInfo, plan, prepared)
	if code != exitOK {
		return code
	}
	report, err := experiment.NewDecodingReport(plan, obs)
	if err != nil {
		errPrint("could not analyze decoding evidence", err.Error(), "")
		return exitError
	}
	if !saveTimingJSON(strings.TrimSpace(opts.out), report) {
		return exitError
	}
	return displayDecoding(opts.mode, report)
}

func prepareLiveDecoding(
	ctx context.Context, client *llamaserver.Client, absArtifact string, opts decodingOptions,
) (experiment.DecodingPlan, []preparedDecodingTask, record.ModelIdentity, llamaserver.ProbeInfo, int) {
	name := filepath.Base(absArtifact)
	identity, err := record.NewModelIdentity(name, name, "llama-server", "llama-server", "", absArtifact, 0)
	if err != nil {
		errPrint("could not bind local artifact", err.Error(), "")
		return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	info, err := client.ProbeInfo(ctx)
	if err != nil {
		errPrint("server probe unavailable", err.Error(), "verify llama-server is reachable and serving the artifact")
		return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !filepath.IsAbs(info.ModelPath) || filepath.Clean(info.ModelPath) != absArtifact {
		errPrint("server model path differs from --artifact", "", "point --artifact to the exact file served by llama-server")
		return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !client.AllIdle(ctx) {
		errPrint("server slots are busy or unreadable", "", "wait until every llama-server slot is idle")
		return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	plan, prepared, err := buildLiveDecodingPlan(ctx, client, info, identity.Value, opts)
	if err != nil {
		if ctx.Err() != nil {
			return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitInterrupt
		}
		errPrint("live decoding preflight blocked", err.Error(), "")
		return experiment.DecodingPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	return plan, prepared, identity, info, exitOK
}

func buildLiveDecodingPlan(
	ctx context.Context, client *llamaserver.Client, info llamaserver.ProbeInfo, artifactDigest string, opts decodingOptions,
) (experiment.DecodingPlan, []preparedDecodingTask, error) {
	buildSHA, err := autoDigest(info.Build)
	if err != nil {
		return experiment.DecodingPlan{}, nil, err
	}
	spec, hashes, err := loadPromptRenderCodingSpec()
	if err != nil {
		return experiment.DecodingPlan{}, nil, err
	}
	prepared, err := buildDecodingTasks(spec, opts.seed, opts.repeats)
	if err != nil {
		return experiment.DecodingPlan{}, nil, err
	}
	supported, err := client.ProbeGrammarSupport(ctx, ollama.Sampling{Seed: int(opts.seed % 1_000_000)})
	if err != nil {
		return experiment.DecodingPlan{}, nil, err
	}
	support := experiment.GrammarSupportUnsupported
	if supported {
		support = experiment.GrammarSupportSupported
		if err := tokenizeDecodingTasks(ctx, client, info.Context, opts.numPredict, prepared); err != nil {
			return experiment.DecodingPlan{}, nil, err
		}
	}
	plan, err := sealDecodingPlan(buildSHA, artifactDigest, info.Context, support, opts.numPredict, hashes.TaskSetSHA256, opts.seed, prepared)
	if err != nil {
		return experiment.DecodingPlan{}, nil, err
	}
	for i := range prepared {
		prepared[i].plan = plan.Tasks[i]
	}
	return plan, prepared, nil
}

func tokenizeDecodingTasks(
	ctx context.Context, client *llamaserver.Client, ctxLimit, numPredict int, prepared []preparedDecodingTask,
) error {
	for i := range prepared {
		ids, err := client.TokenIDs(ctx, prepared[i].prompt)
		if err != nil {
			return err
		}
		if len(ids)+numPredict > ctxLimit {
			return fmt.Errorf("task %s requires %d tokens, exceeding server context %d",
				prepared[i].plan.TaskID, len(ids)+numPredict, ctxLimit)
		}
		prepared[i].ids = ids
	}
	return nil
}

func buildDecodingTasks(spec *eval.Spec, seed uint64, repeats int) ([]preparedDecodingTask, error) {
	selected := make([]eval.CheckSpec, 0, len(spec.Checks))
	for _, cs := range spec.Checks {
		if cs.Need != "structured_output" || cs.Family == "csv_strict" || cs.Family == "ndjson_strict" {
			continue
		}
		selected = append(selected, cs)
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].ID < selected[j].ID })
	if len(selected) == 0 {
		return nil, errors.New("no JSON structured_output checks found in battery")
	}
	seedName := fmt.Sprintf("decoding-%d", seed)
	out := make([]preparedDecodingTask, 0, len(selected)*repeats)
	for rep := range repeats {
		for _, cs := range selected {
			taskID := cs.ID
			if repeats > 1 {
				taskID = fmt.Sprintf("%s#%d", cs.ID, rep+1)
			}
			inst := eval.Generate(cs, eval.InstanceSeed(seedName, cs.ID, rep))
			schema, err := decodingTaskSchema(cs, inst)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", taskID, err)
			}
			schemaBytes, err := json.Marshal(schema)
			if err != nil {
				return nil, err
			}
			out = append(out, preparedDecodingTask{
				plan: experiment.DecodingTaskPlan{
					TaskID:       taskID,
					PromptSHA256: experiment.OutputDigest(inst.Prompt),
					SchemaSHA256: experiment.OutputDigest(string(schemaBytes)),
				},
				inst:   inst,
				schema: schema,
				prompt: inst.Prompt,
			})
		}
	}
	return out, nil
}

func sealDecodingPlan(
	buildSHA, artifactDigest string, ctxTokens int, grammarSupport string,
	numPredict int, verifierDigest string, seed uint64, prepared []preparedDecodingTask,
) (experiment.DecodingPlan, error) {
	plans := make([]experiment.DecodingTaskPlan, len(prepared))
	for i, item := range prepared {
		plans[i] = item.plan
	}
	return experiment.NewDecodingPlan(experiment.DecodingPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: buildSHA,
		ArtifactDigest:    artifactDigest,
		Context:           ctxTokens,
		GrammarSupport:    grammarSupport,
		Sampling:          promptRenderSampling(numPredict),
		VerifierDigest:    verifierDigest,
		Seed:              seed,
		Tasks:             plans,
	})
}

func executeLiveDecoding(
	ctx context.Context, client *llamaserver.Client, absArtifact string,
	identity record.ModelIdentity, initialInfo llamaserver.ProbeInfo,
	plan experiment.DecodingPlan, prepared []preparedDecodingTask,
) ([]experiment.DecodingObservation, int) {
	samp := ollama.Sampling{
		Temperature:   plan.Sampling.Temperature,
		TopK:          plan.Sampling.TopK,
		Seed:          plan.Sampling.Seed,
		RepeatPenalty: plan.Sampling.RepeatPenalty,
		NumPredict:    plan.Sampling.NumPredict,
		NumCtx:        plan.Context,
	}
	obs := make([]experiment.DecodingObservation, 0, 2*len(prepared))
	orderIdx := 1
	for _, task := range prepared {
		conditions := []string{experiment.DecodingConditionUnconstrained, experiment.DecodingConditionConstrained}
		if task.plan.Order == experiment.DecodingOrderConstrainedFirst {
			slices.Reverse(conditions)
		}
		for _, cond := range conditions {
			if ctx.Err() != nil {
				return nil, exitInterrupt
			}
			cell, statusCode := runOneDecodingCell(ctx, client, plan, task, cond, orderIdx, samp)
			if statusCode != exitOK {
				return nil, statusCode
			}
			obs = append(obs, cell)
			orderIdx++
		}
	}
	if !verifyPromptRenderEndpointStable(ctx, client, absArtifact, identity, initialInfo) {
		errPrint("discarded decoding samples", "endpoint or artifact changed during measurement", "start a fresh experiment")
		return nil, exitUnresolved
	}
	return obs, exitOK
}

func runOneDecodingCell(
	ctx context.Context, client *llamaserver.Client, plan experiment.DecodingPlan,
	task preparedDecodingTask, cond string, orderIdx int, samp ollama.Sampling,
) (experiment.DecodingObservation, int) {
	if !client.AllIdle(ctx) {
		errPrint("discarded decoding samples", "slots became busy or server became unreadable", "retry on an idle llama-server")
		return experiment.DecodingObservation{}, exitUnresolved
	}
	var schema map[string]any
	if cond == experiment.DecodingConditionConstrained {
		schema = task.schema
	}
	comp, err := client.CompleteTokenIDsWithSchema(ctx, task.ids, schema, samp)
	if err != nil {
		if ctx.Err() != nil {
			return experiment.DecodingObservation{}, exitInterrupt
		}
		if errors.Is(err, llamaserver.ErrGrammarUnsupported) {
			errPrint("server rejected grammar constraint mid-run", err.Error(), "")
			return experiment.DecodingObservation{}, exitUnresolved
		}
		return experiment.DecodingObservation{
			TaskID: task.plan.TaskID, Condition: cond, OrderIndex: orderIdx,
			Outcome: "error", VerifierDigest: plan.VerifierDigest, Reason: "completion_failed",
		}, exitOK
	}
	return gradeDecodingCell(plan, task, cond, orderIdx, comp), exitOK
}

func gradeDecodingCell(
	plan experiment.DecodingPlan, task preparedDecodingTask,
	cond string, orderIdx int, comp llamaserver.TokenCompletion,
) experiment.DecodingObservation {
	syntaxValid := validateDecodingSyntax(comp.Content, task.schema)
	semanticPass, _ := task.inst.Grade(comp.Content)
	outcome := "fail"
	if semanticPass {
		outcome = "pass"
	}
	obs := experiment.DecodingObservation{
		TaskID:         task.plan.TaskID,
		Condition:      cond,
		OrderIndex:     orderIdx,
		SyntaxValid:    syntaxValid,
		SemanticPass:   semanticPass,
		Truncated:      comp.Truncated,
		Outcome:        outcome,
		VerifierDigest: plan.VerifierDigest,
	}
	if comp.PredictedCount > 0 && comp.PredictedMS > 0 {
		obs.DecodeTPS = float64(comp.PredictedCount) / (comp.PredictedMS / 1000.0)
	}
	if !semanticPass {
		diag := eval.ClassifyReasoningFailure(comp.Content, "", comp.Truncated)
		obs.ReasoningDisposition = diag.Disposition
		if !syntaxValid {
			obs.Reason = "invalid_syntax"
		} else {
			obs.Reason = "semantic_mismatch"
		}
	}
	return obs
}

func decodingTaskSchema(cs eval.CheckSpec, inst eval.Instance) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(inst.Canon))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	schema := schemaForJSONValue(root)
	props, _ := schema["properties"].(map[string]any)
	switch cs.Family {
	case "json_extract":
		if _, ok := props["unit_price"]; ok {
			props["unit_price"] = map[string]any{"type": "number"}
		}
	case "json_schema":
		if s, ok := props["status"].(map[string]any); ok {
			s["enum"] = []any{"active", "paused", "closed"}
		}
	case "tool_args":
		if d, ok := props["duration_minutes"].(map[string]any); ok {
			d["enum"] = []any{15, 30, 45, 60}
		}
	}
	return schema, nil
}

func schemaForJSONValue(v any) map[string]any {
	switch val := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(val))
		props := make(map[string]any, len(val))
		for k, elem := range val {
			keys = append(keys, k)
			props[k] = schemaForJSONValue(elem)
		}
		sort.Strings(keys)
		return map[string]any{
			"type": "object", "additionalProperties": false,
			"properties": props, "required": keys,
		}
	case []any:
		if len(val) > 0 {
			return map[string]any{"type": "array", "items": schemaForJSONValue(val[0])}
		}
		return map[string]any{"type": "array"}
	case json.Number:
		if strings.ContainsAny(val.String(), ".eE") {
			return map[string]any{"type": "number"}
		}
		return map[string]any{"type": "integer"}
	case string:
		return map[string]any{"type": "string"}
	case bool:
		return map[string]any{"type": "boolean"}
	default:
		return map[string]any{}
	}
}

func stripSingleFenceForDecoding(raw string) string {
	t := strings.TrimSpace(raw)
	if !strings.HasPrefix(t, "```") {
		return t
	}
	m := decodingFenceRe.FindStringSubmatch(t)
	if len(m) != 2 {
		return t
	}
	return strings.TrimSpace(m[1])
}

func validateDecodingSyntax(raw string, schema map[string]any) bool {
	cleaned := stripSingleFenceForDecoding(raw)
	if err := strictjson.Validate([]byte(cleaned)); err != nil {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(cleaned))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return false
	}
	return validateSchemaValue(val, schema)
}

func validateSchemaValue(val any, schema map[string]any) bool {
	typ, _ := schema["type"].(string)
	switch typ {
	case "object":
		return validateSchemaObject(val, schema)
	case "array":
		return validateSchemaArray(val, schema)
	case "integer":
		return validateSchemaInt(val, schema)
	case "number":
		n, ok := val.(json.Number)
		if !ok {
			return false
		}
		f, err := n.Float64()
		return err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case "string":
		s, ok := val.(string)
		return ok && matchesSchemaEnum(s, schema["enum"])
	case "boolean":
		_, ok := val.(bool)
		return ok
	default:
		return false
	}
}

func validateSchemaObject(val any, schema map[string]any) bool {
	obj, ok := val.(map[string]any)
	if !ok {
		return false
	}
	props, _ := schema["properties"].(map[string]any)
	req, _ := schema["required"].([]string)
	for _, key := range req {
		if _, exists := obj[key]; !exists {
			return false
		}
	}
	for key, elem := range obj {
		sub, known := props[key].(map[string]any)
		if !known || !validateSchemaValue(elem, sub) {
			return false
		}
	}
	return true
}

func validateSchemaArray(val any, schema map[string]any) bool {
	arr, ok := val.([]any)
	if !ok {
		return false
	}
	itemSchema, hasItems := schema["items"].(map[string]any)
	if !hasItems {
		return true
	}
	for _, elem := range arr {
		if !validateSchemaValue(elem, itemSchema) {
			return false
		}
	}
	return true
}

func validateSchemaInt(val any, schema map[string]any) bool {
	n, ok := val.(json.Number)
	if !ok {
		return false
	}
	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != float64(int64(f)) {
		return false
	}
	return matchesSchemaEnum(int64(f), schema["enum"])
}

func matchesSchemaEnum(val any, enumRaw any) bool {
	allowed, ok := enumRaw.([]any)
	if !ok {
		return true
	}
	switch v := val.(type) {
	case string:
		for _, cand := range allowed {
			if s, ok := cand.(string); ok && s == v {
				return true
			}
		}
	case int64:
		for _, cand := range allowed {
			if matchEnumInt(v, cand) {
				return true
			}
		}
	}
	return false
}

func matchEnumInt(want int64, cand any) bool {
	switch c := cand.(type) {
	case int:
		return int64(c) == want
	case int64:
		return c == want
	case float64:
		return int64(c) == want
	default:
		return false
	}
}

func writeDecodingPlan(plan experiment.DecodingPlan, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Decoding comparison plan (sealed; exploratory only)")
		fmt.Fprintf(os.Stdout, "  grammar        %s\n", plan.GrammarSupport)
		fmt.Fprintf(os.Stdout, "  context        %d\n", plan.Context)
		fmt.Fprintf(os.Stdout, "  tasks          %d\n", len(plan.Tasks))
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}

func displayDecoding(mode string, report experiment.DecodingReport) int {
	code := exitOK
	if report.Status != experiment.DecodingStatusCompleted || report.Paired == nil {
		code = exitUnresolved
	}
	switch render.Resolve(mode) {
	case "none":
		return code
	case "json":
		if writeExperimentJSON(report) != exitOK {
			return exitError
		}
		return code
	default:
		fmt.Fprintln(os.Stdout, renderDecodingReport(report))
		return code
	}
}

func renderDecodingReport(report experiment.DecodingReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Grammar vs unconstrained decoding (exploratory)   %s\n", report.Plan.PlanSHA256)
	fmt.Fprintf(&b, "  status         %s   grammar   %s   context   %d   num_predict   %d\n",
		report.Status, report.Plan.GrammarSupport, report.Plan.Context, report.Plan.Sampling.NumPredict)
	fmt.Fprintf(&b, "  unconstrained  syntax=%d/%d semantic=%d/%d syntax_only=%d errors=%d\n",
		report.Unconstrained.SyntaxValid, report.Unconstrained.Total,
		report.Unconstrained.SemanticPass, report.Unconstrained.Total,
		report.Unconstrained.SyntaxValidButSemanticallyWrong, report.Unconstrained.Errors)
	fmt.Fprintf(&b, "  constrained    syntax=%d/%d semantic=%d/%d syntax_only=%d errors=%d\n",
		report.Constrained.SyntaxValid, report.Constrained.Total,
		report.Constrained.SemanticPass, report.Constrained.Total,
		report.Constrained.SyntaxValidButSemanticallyWrong, report.Constrained.Errors)
	if report.Paired != nil {
		fmt.Fprintf(&b, "  paired         tasks=%d repaired_but_wrong=%d syntax_mcnemar_p=%.4f semantic_mcnemar_p=%.4f\n",
			report.Paired.PairedTasks, report.Paired.SyntaxRepairedButSemanticallyWrong,
			report.Paired.SyntaxMcNemarPExact, report.Paired.SemanticMcNemarPExact)
		if report.Paired.DecodeHodgesLehmann != nil && report.Paired.DecodePermutationP != nil {
			fmt.Fprintf(&b, "  decode_tps     hodges_lehmann=%.2f perm_p=%.4f separable=%v\n",
				*report.Paired.DecodeHodgesLehmann, *report.Paired.DecodePermutationP, report.Paired.DecodePermutationSeparable)
		}
	}
	fmt.Fprintf(&b, "  summary        %s", report.Summary)
	return b.String()
}
