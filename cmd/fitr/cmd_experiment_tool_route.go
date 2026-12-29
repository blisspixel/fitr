package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/openaicompat"
	"github.com/blisspixel/fitr/internal/render"
)

type toolRouteOptions struct {
	model             string
	live              bool
	endpoint          string
	backend           string
	armBMode          string
	catalogPath       string
	ctxTokens         int
	numPredict        int
	instancesPerFam   int
	aaPairs           int
	seed              uint64
	timeoutSec        int
	toolChoice        string
	parallelToolCalls string
	buildVersion      string
	digest            string
	planOut           string
	out               string
	mode              string
	liveFlags         bool
}

type preparedToolRoutePair struct {
	plan experiment.ToolRoutePairPlan
	inst eval.Instance
}

type toolRouteClientSet struct {
	backendKind    string
	runtimeBuild   string
	artifactDigest string
	baseURL        string
	ollama         *ollama.Client
	llama          *llamaserver.Client
	oai            *openaicompat.Client
}

func cmdExperimentToolRoute(ctx context.Context, args []string) int {
	opts, code, ok := parseToolRouteFlags(args)
	if !ok {
		return code
	}
	if !opts.live && opts.planOut == "" && opts.out == "" && experimentBundlePath(opts.model) {
		return reopenToolRouteReport(opts)
	}
	if err := eval.VerifyToolRouteGraders(); err != nil {
		errPrint("tool-route grader self-test failed: "+err.Error(), "", "")
		return exitError
	}
	var parsedCatalog *experiment.ParsedToolCatalog
	if strings.TrimSpace(opts.catalogPath) != "" {
		if err := eval.VerifyToolCatalogGraders(); err != nil {
			errPrint("tool-catalog grader self-test failed: "+err.Error(), "", "")
			return exitError
		}
		cat, err := experiment.LoadToolCatalog(opts.catalogPath)
		if err != nil {
			errPrint("could not load saved MCP catalog: "+err.Error(), opts.catalogPath,
				"pass a joined MCP tools/list JSON file with no nextCursor")
			return exitError
		}
		parsedCatalog = &cat
	}
	if opts.live {
		return runLiveToolRoute(ctx, opts, parsedCatalog)
	}
	if opts.endpoint != "" {
		errPrint("--endpoint requires --live", "", "add --live or omit --endpoint for an offline sealed plan")
		return exitUsage
	}
	return offlineToolRoutePlan(opts, parsedCatalog)
}

func parseToolRouteFlags(args []string) (toolRouteOptions, int, bool) {
	fs := commandFlags("experiment tool-route")
	var opts toolRouteOptions
	fs.BoolVar(&opts.live, "live", false, "run single-flight paired route check against a local runtime")
	fs.StringVar(&opts.endpoint, "endpoint", "", "loopback runtime base URL for --live (default: backend auto-detect)")
	fs.StringVar(&opts.backend, "backend", "auto", "auto|ollama|llama-server|openai")
	fs.StringVar(&opts.armBMode, "arm-b", experiment.ToolRouteArmBModeOAIStream, "comparison arm: oai-stream|native-stream|oai-nonstream")
	fs.StringVar(&opts.catalogPath, "catalog", "", "optional saved MCP tools/list JSON catalog")
	fs.IntVar(&opts.ctxTokens, "ctx", 8192, "context size in tokens")
	fs.IntVar(&opts.numPredict, "num-predict", experiment.DefaultToolRouteNumPredict, "maximum output tokens per turn")
	fs.IntVar(&opts.instancesPerFam, "k", experiment.DefaultToolRouteInstancesPerFamily, "paired instances per family (1..16)")
	fs.IntVar(&opts.aaPairs, "aa-pairs", experiment.DefaultToolRouteAAControlPairs, "Arm-A-vs-Arm-A control pairs (0..24)")
	fs.Uint64Var(&opts.seed, "seed", 7, "deterministic seed for task generation and ABBA order")
	fs.IntVar(&opts.timeoutSec, "timeout", 120, "per-request timeout in seconds for --live route calls")
	fs.StringVar(&opts.toolChoice, "tool-choice", "", "optional declared tool_choice for OpenAI-compatible arm B: auto|required|none")
	fs.StringVar(&opts.parallelToolCalls, "parallel-tool-calls", "", "optional declared parallel_tool_calls for OpenAI-compatible arm B: true|false")
	fs.StringVar(&opts.buildVersion, "build-version", "", "declared runtime build label for offline plan sealing")
	fs.StringVar(&opts.digest, "digest", "", "optional artifact SHA-256 digest for offline plan sealing")
	fs.StringVar(&opts.planOut, "plan-out", "", "optional path to write sealed tool-route plan JSON (mode 0600)")
	fs.StringVar(&opts.out, "out", "", "optional path to write sealed tool-route report JSON (mode 0600)")
	fs.StringVar(&opts.mode, "display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return opts, code, false
	}
	if !render.ValidMode(opts.mode) || fs.NArg() != 1 || opts.timeoutSec < 1 || opts.timeoutSec > 1800 {
		errPrint("invalid experiment tool-route arguments", "",
			"fitr experiment tool-route <model> [--live] [--backend ollama|llama-server|openai] [--plan-out FILE] [--out FILE]")
		return opts, exitUsage, false
	}
	fs.Visit(func(f *flag.Flag) {
		opts.liveFlags = opts.liveFlags || f.Name != "display"
	})
	opts.model = fs.Arg(0)
	return opts, exitOK, true
}

func parseOptionalBoolFlag(raw string) (*bool, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return nil, nil
	}
	v, err := strconv.ParseBool(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid boolean value %q (use true or false)", raw)
	}
	return &v, nil
}

func reopenToolRouteReport(opts toolRouteOptions) int {
	if opts.liveFlags {
		errPrint("live tool-route flags cannot be applied to a saved report", opts.model,
			"remove live flags or pass a model name to seal a new plan")
		return exitUsage
	}
	raw, err := boundedio.ReadFile(opts.model, maxTimingReportBytes)
	if err != nil {
		errPrint("could not read tool-route report", "", "use a readable regular file up to 1 MiB")
		return exitError
	}
	report, err := experiment.ReplayToolRouteReport(raw)
	if err != nil {
		errPrint("invalid or tampered tool-route report: "+err.Error(), opts.model,
			"pass a report written by fitr experiment tool-route --out FILE")
		return exitError
	}
	return displayToolRouteReport(opts.mode, report)
}

func offlineToolRoutePlan(opts toolRouteOptions, parsedCatalog *experiment.ParsedToolCatalog) int {
	backendKind := strings.ToLower(strings.TrimSpace(opts.backend))
	if backendKind == "" || backendKind == "auto" {
		backendKind = "ollama"
	}
	if backendKind == "llamaserver" {
		backendKind = "llama-server"
	}
	buildVer := strings.TrimSpace(opts.buildVersion)
	if buildVer == "" {
		buildVer = backendKind + " offline-plan"
	}
	plan, _, code := buildSealedToolRoutePlan(opts, backendKind, buildVer, strings.TrimSpace(opts.digest), parsedCatalog)
	if code != exitOK {
		return code
	}
	if err := writeToolRouteJSONFile(opts.planOut, plan); err != nil {
		errPrint("could not write tool-route plan: "+err.Error(), "", "")
		return exitError
	}
	report, err := experiment.DeriveToolRouteReport(plan, nil)
	if err != nil {
		errPrint("could not build planned tool-route report: "+err.Error(), "", "")
		return exitError
	}
	if err := writeToolRouteJSONFile(opts.out, report); err != nil {
		errPrint("could not write tool-route report: "+err.Error(), "", "")
		return exitError
	}
	return displayToolRouteReport(opts.mode, report)
}

func runLiveToolRoute(ctx context.Context, opts toolRouteOptions, parsedCatalog *experiment.ParsedToolCatalog) int {
	clients, code := resolveToolRouteClients(ctx, opts)
	if code != exitOK {
		return code
	}
	plan, prepared, code := buildSealedToolRoutePlan(opts, clients.backendKind, clients.runtimeBuild, clients.artifactDigest, parsedCatalog)
	if code != exitOK {
		return code
	}
	if err := writeToolRouteJSONFile(opts.planOut, plan); err != nil {
		errPrint("could not write tool-route plan: "+err.Error(), "", "")
		return exitError
	}
	obs, code := executeLiveToolRoute(ctx, clients, plan, prepared, time.Duration(opts.timeoutSec)*time.Second)
	if code != exitOK {
		return code
	}
	report, err := experiment.DeriveToolRouteReport(plan, obs)
	if err != nil {
		errPrint("could not derive tool-route report: "+err.Error(), "", "")
		return exitError
	}
	if err := writeToolRouteJSONFile(opts.out, report); err != nil {
		errPrint("could not write tool-route report: "+err.Error(), "", "")
		return exitError
	}
	return displayToolRouteReport(opts.mode, report)
}

func buildSealedToolRoutePlan(
	opts toolRouteOptions, backendKind, runtimeBuild, artifactDigest string, parsedCatalog *experiment.ParsedToolCatalog,
) (experiment.ToolRoutePlan, []preparedToolRoutePair, int) {
	parallel, err := parseOptionalBoolFlag(opts.parallelToolCalls)
	if err != nil {
		errPrint("invalid --parallel-tool-calls", err.Error(), "use true or false")
		return experiment.ToolRoutePlan{}, nil, exitUsage
	}
	armA, armB, err := experiment.DefaultToolRoutePair(backendKind, opts.armBMode, opts.toolChoice, parallel)
	if err != nil {
		errPrint("invalid tool-route configuration", err.Error(), "check --backend, --arm-b, --tool-choice, and --parallel-tool-calls")
		return experiment.ToolRoutePlan{}, nil, exitUsage
	}
	families, prepared, verifierDigest, catSummary, err := buildToolRoutePairs(opts, parsedCatalog)
	if err != nil {
		errPrint("could not prepare tool-route pairs", err.Error(), "")
		return experiment.ToolRoutePlan{}, nil, exitError
	}
	pairPlans := make([]experiment.ToolRoutePairPlan, len(prepared))
	for i, item := range prepared {
		pairPlans[i] = item.plan
	}
	minDisc := min(experiment.DefaultToolRouteMinDiscordantFams, len(families))
	plan, err := experiment.NewToolRoutePlan(experiment.ToolRoutePlanSpec{
		Model:                 normalizeModelRef(opts.model),
		Backend:               backendKind,
		RuntimeBuild:          runtimeBuild,
		ArtifactDigest:        artifactDigest,
		Context:               opts.ctxTokens,
		NumPredict:            opts.numPredict,
		Sampling:              promptRenderSampling(opts.numPredict),
		ArmA:                  armA,
		ArmB:                  armB,
		Catalog:               catSummary,
		Families:              families,
		InstancesPerFamily:    opts.instancesPerFam,
		AAControlPairs:        opts.aaPairs,
		McNemarAlpha:          experiment.DefaultToolRouteMcNemarAlpha,
		MinDiscordantFamilies: minDisc,
		Seed:                  opts.seed,
		VerifierDigest:        verifierDigest,
		Pairs:                 pairPlans,
	})
	if err != nil {
		errPrint("invalid tool-route plan", err.Error(), "check --ctx, --num-predict, -k, and --aa-pairs")
		return experiment.ToolRoutePlan{}, nil, exitUsage
	}
	for i := range prepared {
		prepared[i].plan = plan.Pairs[i]
	}
	return plan, prepared, exitOK
}

func buildToolRoutePairs(
	opts toolRouteOptions, parsedCatalog *experiment.ParsedToolCatalog,
) ([]string, []preparedToolRoutePair, string, *experiment.ToolCatalogSummary, error) {
	if parsedCatalog != nil {
		return buildCatalogToolRoutePairs(opts, *parsedCatalog)
	}
	spec, hashes, err := loadPromptRenderCodingSpec()
	if err != nil {
		return nil, nil, "", nil, err
	}
	checks, err := eval.CanonicalToolRouteSpecs(spec)
	if err != nil {
		return nil, nil, "", nil, err
	}
	families := make([]string, len(checks))
	for i, cs := range checks {
		families[i] = cs.Family
	}
	seedName := "tool-route-" + strconv.FormatUint(opts.seed, 10)
	prepared := make([]preparedToolRoutePair, 0, len(checks)*opts.instancesPerFam+opts.aaPairs)
	for _, cs := range checks {
		for instIdx := 1; instIdx <= opts.instancesPerFam; instIdx++ {
			instSeed := eval.InstanceSeed(seedName, cs.ID, instIdx-1)
			inst := eval.Generate(cs, instSeed)
			prepared = append(prepared, preparedToolRoutePair{
				plan: experiment.ToolRoutePairPlan{
					PairID:       fmt.Sprintf("%s#%d", cs.Family, instIdx),
					Kind:         experiment.ToolRouteKindPaired,
					Family:       cs.Family,
					Need:         cs.Need,
					Instance:     instIdx,
					Seed:         instSeed,
					PromptSHA256: experiment.OutputDigest(inst.Prompt),
				},
				inst: inst,
			})
		}
	}
	for i := range opts.aaPairs {
		cs := checks[i%len(checks)]
		aaSeed := eval.InstanceSeed(seedName+":aa", cs.ID, i)
		inst := eval.Generate(cs, aaSeed)
		prepared = append(prepared, preparedToolRoutePair{
			plan: experiment.ToolRoutePairPlan{
				PairID:       fmt.Sprintf("aa:%s#%d", cs.Family, i+1),
				Kind:         experiment.ToolRouteKindAAControl,
				Family:       cs.Family,
				Need:         cs.Need,
				Instance:     i + 1,
				Seed:         aaSeed,
				PromptSHA256: experiment.OutputDigest(inst.Prompt),
			},
			inst: inst,
		})
	}
	return families, prepared, hashes.TaskSetSHA256, nil, nil
}

func buildCatalogToolRoutePairs(
	opts toolRouteOptions, cat experiment.ParsedToolCatalog,
) ([]string, []preparedToolRoutePair, string, *experiment.ToolCatalogSummary, error) {
	families := []string{experiment.ToolCatalogArmSelection, experiment.ToolCatalogArmRestraint}
	prepared := make([]preparedToolRoutePair, 0, 2*opts.instancesPerFam+opts.aaPairs)
	for instIdx := 1; instIdx <= opts.instancesPerFam; instIdx++ {
		seed := opts.seed + uint64(instIdx-1)
		selPair, err := buildOneCatalogPair(experiment.ToolCatalogArmSelection, "tool_calling", experiment.ToolRouteKindPaired, instIdx, seed, cat.Tools)
		if err != nil {
			return nil, nil, "", nil, err
		}
		resPair, err := buildOneCatalogPair(experiment.ToolCatalogArmRestraint, "tool_restraint", experiment.ToolRouteKindPaired, instIdx, seed, cat.Tools)
		if err != nil {
			return nil, nil, "", nil, err
		}
		prepared = append(prepared, selPair, resPair)
	}
	for i := range opts.aaPairs {
		seed := opts.seed + 10_000 + uint64(i)
		fam, need := experiment.ToolCatalogArmSelection, "tool_calling"
		if i%2 == 1 {
			fam, need = experiment.ToolCatalogArmRestraint, "tool_restraint"
		}
		pair, err := buildOneCatalogPair(fam, need, experiment.ToolRouteKindAAControl, i+1, seed, cat.Tools)
		if err != nil {
			return nil, nil, "", nil, err
		}
		prepared = append(prepared, pair)
	}
	catSummary := cat.Summary
	return families, prepared, experiment.OutputDigest("fitr.eval.tool-catalog.v1:" + cat.Summary.CatalogSHA256), &catSummary, nil
}

func buildOneCatalogPair(
	family, need, kind string, instIdx int, seed uint64, tools []ollama.Tool,
) (preparedToolRoutePair, error) {
	var inst eval.Instance
	var err error
	if family == experiment.ToolCatalogArmSelection {
		inst, err = eval.BuildCatalogFanoutInstance(seed, tools)
	} else {
		inst, err = eval.BuildCatalogRestraintInstance(seed, tools)
	}
	if err != nil {
		return preparedToolRoutePair{}, err
	}
	pairID := fmt.Sprintf("%s#%d", family, instIdx)
	if kind == experiment.ToolRouteKindAAControl {
		pairID = "aa:" + pairID
	}
	return preparedToolRoutePair{
		plan: experiment.ToolRoutePairPlan{
			PairID:       pairID,
			Kind:         kind,
			Family:       family,
			Need:         need,
			Instance:     instIdx,
			Seed:         seed,
			PromptSHA256: experiment.OutputDigest(inst.Prompt),
		},
		inst: inst,
	}, nil
}

func resolveToolRouteClients(ctx context.Context, opts toolRouteOptions) (toolRouteClientSet, int) {
	model := normalizeModelRef(opts.model)
	b, code := resolveToolRouteBackend(ctx, model, opts)
	if code != exitOK {
		return toolRouteClientSet{}, code
	}
	return buildToolRouteClientSet(ctx, b, model)
}

func resolveToolRouteBackend(ctx context.Context, model string, opts toolRouteOptions) (llm.Backend, int) {
	if strings.TrimSpace(opts.endpoint) == "" {
		return newBackend(ctx, model, opts.backend, false)
	}
	cleanURL, err := validateLoopbackToolRouteEndpoint(opts.endpoint)
	if err != nil {
		errPrint("invalid --endpoint", err.Error(), "use a loopback HTTP URL such as http://127.0.0.1:11434")
		return nil, exitUsage
	}
	kind := strings.ToLower(strings.TrimSpace(opts.backend))
	if kind == "" || kind == "auto" {
		kind = "ollama"
	}
	b, err := backendAt(kind, cleanURL)
	if err != nil {
		errPrint("could not configure tool-route backend", err.Error(), "")
		return nil, exitUsage
	}
	return b, exitOK
}

func validateLoopbackToolRouteEndpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("tool-route --endpoint must be a loopback HTTP URL with no credentials, query, or fragment")
	}
	host := strings.ToLower(u.Hostname())
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", errors.New("tool-route --endpoint must target a loopback host")
		}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func buildToolRouteClientSet(ctx context.Context, b llm.Backend, model string) (toolRouteClientSet, int) {
	ver := strings.TrimSpace(b.Version(ctx))
	if ver == "" {
		ver = b.Name()
	}
	set := toolRouteClientSet{
		backendKind:    b.Name(),
		runtimeBuild:   ver,
		artifactDigest: verifiedModelArtifactDigest(ctx, b, model),
		baseURL:        strings.TrimRight(b.URL(), "/"),
	}
	switch c := b.(type) {
	case *ollama.Client:
		set.ollama = c
		oaiClient, err := openaicompat.NewAt(set.baseURL, openaicompat.CredentialsDisabled)
		if err != nil {
			errPrint("could not configure Ollama /v1 route client", err.Error(), "")
			return toolRouteClientSet{}, exitError
		}
		set.oai = oaiClient
	case *llamaserver.Client:
		set.llama = c
	case *openaicompat.Client:
		set.oai = c
	default:
		errPrint("unsupported backend for tool-route experiment", b.Name(), "")
		return toolRouteClientSet{}, exitUsage
	}
	return set, exitOK
}

func executeLiveToolRoute(
	ctx context.Context, clients toolRouteClientSet, plan experiment.ToolRoutePlan,
	prepared []preparedToolRoutePair, reqTimeout time.Duration,
) ([]experiment.ToolRouteObservation, int) {
	samp := ollama.Sampling{
		Temperature:   plan.Sampling.Temperature,
		TopK:          plan.Sampling.TopK,
		Seed:          plan.Sampling.Seed,
		RepeatPenalty: plan.Sampling.RepeatPenalty,
		NumPredict:    plan.Sampling.NumPredict,
		NumCtx:        plan.Context,
	}
	obs := make([]experiment.ToolRouteObservation, 0, 2*len(prepared))
	orderIdx := 1
	stopped := false

	for _, item := range prepared {
		for slot := 1; slot <= 2; slot++ {
			armName := toolRouteSlotArm(item.plan.Order, slot)
			if stopped {
				obs = append(obs, experiment.ToolRouteObservation{
					PairID:         item.plan.PairID,
					Kind:           item.plan.Kind,
					Family:         item.plan.Family,
					Arm:            armName,
					Slot:           slot,
					OrderIndex:     orderIdx,
					Outcome:        experiment.ToolRouteOutcomeSkippedFault,
					VerifierDigest: plan.VerifierDigest,
				})
				orderIdx++
				continue
			}
			if ctx.Err() != nil {
				fmt.Fprintln(os.Stderr, "\ninterrupted")
				return nil, exitInterrupt
			}
			cell := runOneToolRouteSlot(ctx, clients, plan, item, armName, slot, orderIdx, samp, reqTimeout)
			obs = append(obs, cell)
			orderIdx++
			if cell.Outcome == experiment.ToolRouteOutcomeRouteFault || cell.Outcome == experiment.ToolRouteOutcomeUnsupported {
				stopped = true
			}
		}
	}
	return obs, exitOK
}

func toolRouteSlotArm(order string, slot int) string {
	switch order {
	case experiment.ToolRouteOrderAB:
		if slot == 1 {
			return experiment.ToolRouteArmA
		}
		return experiment.ToolRouteArmB
	case experiment.ToolRouteOrderBA:
		if slot == 1 {
			return experiment.ToolRouteArmB
		}
		return experiment.ToolRouteArmA
	default:
		if slot == 1 {
			return experiment.ToolRouteArmA
		}
		return experiment.ToolRouteArmARepeat
	}
}

func runOneToolRouteSlot(
	ctx context.Context, clients toolRouteClientSet, plan experiment.ToolRoutePlan,
	item preparedToolRoutePair, armName string, slot, orderIdx int,
	samp ollama.Sampling, reqTimeout time.Duration,
) experiment.ToolRouteObservation {
	route := plan.ArmA
	if armName == experiment.ToolRouteArmB {
		route = plan.ArmB
	}
	reqCtx, cancel := context.WithTimeout(ctx, reqTimeout)
	defer cancel()

	msgs := []ollama.Message{{Role: "user", Content: item.inst.Prompt}}
	msg, metrics, err := invokeToolRoute(reqCtx, clients, plan.Model, msgs, item.inst.Tools, samp, route)
	cell := experiment.ToolRouteObservation{
		PairID:         item.plan.PairID,
		Kind:           item.plan.Kind,
		Family:         item.plan.Family,
		Arm:            armName,
		Slot:           slot,
		OrderIndex:     orderIdx,
		ClientDerived:  route.Stream || clients.backendKind == "openai",
		VerifierDigest: plan.VerifierDigest,
	}
	if err != nil {
		outcome, faultClass := experiment.ClassifyToolRouteError(err)
		cell.Outcome = outcome
		cell.FaultClass = faultClass
		return cell
	}
	cell.DoneReason = sanitizeToolRouteDoneReason(metrics.DoneReason)
	cell.Truncated = metrics.Truncated
	cell.ClientDerived = metrics.ClientDerived || route.Stream
	if metrics.PromptTokens >= 0 {
		cell.PromptTokens = new(metrics.PromptTokens)
	}
	if metrics.EvalCount >= 0 {
		cell.OutputTokens = new(metrics.EvalCount)
	}
	passed, detail := item.inst.GradeCall(msg)
	if passed {
		cell.Outcome = experiment.ToolRouteOutcomePass
		return cell
	}
	cell.Outcome = experiment.ToolRouteOutcomeFail
	cell.FailureMode = eval.ClassifyToolFailureMode(detail)
	return cell
}

func invokeToolRoute(
	ctx context.Context, clients toolRouteClientSet, model string,
	msgs []ollama.Message, tools []ollama.Tool, samp ollama.Sampling, route experiment.ToolRouteIdentity,
) (ollama.Message, ollama.Metrics, error) {
	if route.Path == "/api/chat" {
		if clients.ollama == nil {
			return ollama.Message{}, ollama.Metrics{}, &openaicompat.APIError{StatusCode: http.StatusNotFound, Message: "/api/chat unavailable"}
		}
		if route.Stream {
			return clients.ollama.ChatStream(ctx, model, msgs, tools, samp)
		}
		return clients.ollama.Chat(ctx, model, msgs, tools, samp)
	}
	opts := oai.ChatRouteOptions{
		Stream:            route.Stream,
		IncludeUsage:      route.Stream,
		IncludeExtensions: route.SamplerExtensions,
		ToolChoice:        route.ToolChoice,
		ParallelToolCalls: route.ParallelToolCalls,
		ReasoningEffort:   parseReasoningEffortField(route.ReasoningField),
	}
	if clients.llama != nil {
		if route.Stream {
			return clients.llama.ChatStream(ctx, model, msgs, tools, samp, opts)
		}
		return clients.llama.Chat(ctx, model, msgs, tools, samp)
	}
	if clients.oai == nil {
		return ollama.Message{}, ollama.Metrics{}, &openaicompat.APIError{StatusCode: http.StatusNotFound, Message: "/v1/chat/completions unavailable"}
	}
	if !route.Stream && opts.ToolChoice == "" && opts.ParallelToolCalls == nil && opts.ReasoningEffort == "" {
		return clients.oai.Chat(ctx, model, msgs, tools, samp)
	}
	return clients.oai.ChatWithRoute(ctx, model, msgs, tools, samp, opts)
}

func parseReasoningEffortField(field string) string {
	val, ok := strings.CutPrefix(strings.TrimSpace(field), "reasoning_effort=")
	if !ok {
		return ""
	}
	return val
}

func sanitizeToolRouteDoneReason(reason string) string {
	reason = strings.TrimSpace(reason)
	reason = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(reason)
	if len(reason) > 64 {
		reason = reason[:64]
	}
	return reason
}

func writeToolRouteJSONFile(path string, v any) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(raw, '\n'), 0o600)
}

func displayToolRouteReport(mode string, report experiment.ToolRouteReport) int {
	switch render.Resolve(mode) {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint("could not encode tool-route report: "+err.Error(), "", "")
			return exitError
		}
	default:
		writeToolRouteText(report)
	}
	return toolRouteExitCode(report.Status)
}

func toolRouteExitCode(status string) int {
	switch status {
	case experiment.ToolRouteStatusAgreed, experiment.ToolRouteStatusFamilyFinding, experiment.ToolRouteStatusPlanned:
		return exitOK
	case experiment.ToolRouteStatusDiverged:
		return exitGates
	case experiment.ToolRouteStatusRouteFault, experiment.ToolRouteStatusInconclusive, experiment.ToolRouteStatusRouteUnsupported:
		return exitUnresolved
	default:
		return exitError
	}
}

func writeToolRouteText(report experiment.ToolRouteReport) {
	fmt.Fprintf(os.Stdout, "TOOL ROUTE  %s  [%s]  decision=%s\n",
		terminalText(report.Plan.Model), strings.ToUpper(report.Status), report.PilotDecision)
	fmt.Fprintf(os.Stdout, "  runtime   %s (%s)  ctx=%d  num_predict=%d\n",
		terminalText(report.Plan.RuntimeBuild), report.Plan.Backend, report.Plan.Context, report.Plan.NumPredict)
	fmt.Fprintf(os.Stdout, "  plan      %s\n", report.Plan.PlanSHA256)
	writeToolRouteArmLine("arm_a", report.ArmA)
	writeToolRouteArmLine("arm_b", report.ArmB)
	fmt.Fprintf(os.Stdout, "  paired    graded=%d/%d  both_pass=%d  both_fail=%d  a_only=%d  b_only=%d  disc_fams=%d  mcnemar_p=%.4f\n",
		report.Paired.GradedPairs, report.Paired.PlannedPairs,
		report.Paired.BothPass, report.Paired.BothFail,
		report.Paired.ArmAOnlyPass, report.Paired.ArmBOnlyPass,
		report.Paired.DiscordantFamilies, report.Paired.McNemarPExact)
	if report.AAControl != nil {
		fmt.Fprintf(os.Stdout, "  aa_ctrl   graded=%d/%d  discordant=%d  noisy=%t\n",
			report.AAControl.GradedPairs, report.AAControl.PlannedPairs,
			report.AAControl.DiscordantPairs, report.AAControl.Noisy)
	}
	if report.RouteFault != nil {
		fmt.Fprintf(os.Stdout, "  fault     pair=%s arm=%s class=%s skipped=%d\n",
			report.RouteFault.FirstFaultPairID, report.RouteFault.FirstFaultArm,
			report.RouteFault.FirstFaultClass, report.RouteFault.SkippedCells)
		fmt.Fprintf(os.Stdout, "  advisory  %s\n", report.RouteFault.RestartAdvisory)
	}
	fmt.Fprintf(os.Stdout, "  summary   %s\n", report.Summary)
	fmt.Fprintf(os.Stdout, "  scope     %s\n", report.ScopeLimit)
}

func writeToolRouteArmLine(label string, arm experiment.ToolRouteArmSummary) {
	line := fmt.Sprintf("  %-9s %s (%s stream=%t)  graded=%d/%d  pass=%d  fail=%d",
		label, arm.Route.Name, arm.Route.Path, arm.Route.Stream,
		arm.Graded, arm.Planned, arm.Passed, arm.Failed)
	if arm.RouteFaults > 0 {
		line += fmt.Sprintf("  faults=%d", arm.RouteFaults)
	}
	if len(arm.FailureModes) > 0 {
		keys := make([]string, 0, len(arm.FailureModes))
		for k := range arm.FailureModes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s=%d", k, arm.FailureModes[k]))
		}
		line += "  modes=" + strings.Join(parts, ",")
	}
	fmt.Fprintln(os.Stdout, line)
}

func replayToolRouteReport(raw []byte) (experiment.ToolRouteReport, bool) {
	rep, err := experiment.ReplayToolRouteReport(raw)
	return rep, err == nil
}
