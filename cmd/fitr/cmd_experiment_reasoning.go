package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

type reasoningOptions struct {
	live            bool
	endpoint        string
	artifact        string
	digest          string
	buildDigest     string
	templateDigest  string
	ctxTokens       int
	numPredict      int
	reasoningBudget int
	repeats         int
	seed            uint64
	planOut         string
	out             string
	mode            string
}

type preparedReasoningTask struct {
	plan   experiment.ReasoningTaskPlan
	inst   eval.Instance
	disIDs []int
	enIDs  []int
}

func runExperimentReasoning(ctx context.Context, args []string) int {
	opts, code, ok := parseReasoningFlags(args)
	if !ok {
		return code
	}
	if opts.live {
		return runLiveReasoning(ctx, opts)
	}
	if opts.endpoint != "" || opts.out != "" {
		errPrint("--endpoint and --out require --live", "", "add --live or use --plan-out for an offline plan")
		return exitUsage
	}
	return offlineReasoningPlan(opts)
}

func parseReasoningFlags(args []string) (reasoningOptions, int, bool) {
	fs := commandFlags("experiment reasoning")
	var opts reasoningOptions
	fs.BoolVar(&opts.live, "live", false, "measure thinking disabled vs bounded thinking enabled on a local llama-server")
	fs.StringVar(&opts.endpoint, "endpoint", "", "literal loopback llama-server URL")
	fs.StringVar(&opts.artifact, "artifact", "", "local model file reported by the server")
	fs.StringVar(&opts.digest, "digest", "", "declared artifact SHA-256 digest for offline planning")
	fs.StringVar(&opts.buildDigest, "build-digest", "", "declared server build SHA-256 digest for offline planning")
	fs.StringVar(&opts.templateDigest, "template-digest", "", "optional chat template SHA-256 digest (or missing) for offline planning")
	fs.IntVar(&opts.ctxTokens, "ctx", 8192, "context size in tokens")
	fs.IntVar(&opts.numPredict, "num-predict", 300, "token cap for the thinking-disabled arm")
	fs.IntVar(&opts.reasoningBudget, "reasoning-budget", 1024, "token cap for the bounded thinking-enabled arm")
	fs.IntVar(&opts.repeats, "k", 1, "repeats across built-in reasoning families (1..5)")
	fs.Uint64Var(&opts.seed, "seed", 7, "deterministic seed for task instances and cell counterbalancing")
	fs.StringVar(&opts.planOut, "plan-out", "", "optional path to write sealed reasoning plan JSON (mode 0600)")
	fs.StringVar(&opts.out, "out", "", "live report JSON path (mode 0600)")
	fs.StringVar(&opts.mode, "display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return opts, code, false
	}
	if fs.NArg() != 0 || !render.ValidMode(opts.mode) || opts.repeats < 1 || opts.repeats > 5 ||
		opts.numPredict <= 0 || opts.reasoningBudget < opts.numPredict {
		errPrint("invalid reasoning arguments", "",
			"fitr experiment reasoning --live --endpoint URL --artifact FILE [--reasoning-budget 1024] --out FILE")
		return opts, exitUsage, false
	}
	return opts, exitOK, true
}

func offlineReasoningPlan(opts reasoningOptions) int {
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
	prepared, err := buildReasoningTasks(spec, opts.seed, opts.repeats)
	if err != nil {
		errPrint("could not build reasoning tasks", err.Error(), "")
		return exitError
	}
	support, tmplSHA := resolveOfflineTemplateOption(opts.templateDigest, prepared)
	plan, err := sealReasoningPlan(strings.TrimSpace(opts.buildDigest), artifactDigest, opts.ctxTokens, support, tmplSHA, opts, hashes.TaskSetSHA256, prepared)
	if err != nil {
		errPrint("invalid reasoning plan", err.Error(), "")
		return exitUsage
	}
	if err := checkUniqueNewDestinations(opts.planOut, ""); err != nil {
		errPrint("invalid output path", err.Error(), "choose a new writable file path")
		return exitUsage
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	return writeReasoningPlan(plan, render.Resolve(opts.mode))
}

func resolveOfflineTemplateOption(raw string, prepared []preparedReasoningTask) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == experiment.PromptTemplateMissing {
		return experiment.PromptTemplateMissing, ""
	}
	for i := range prepared {
		prepared[i].plan.EnabledTokenSHA256 = experiment.OutputDigest("offline:enabled:" + prepared[i].inst.Prompt)
		prepared[i].plan.EnabledTokenCount = prepared[i].plan.DisabledTokenCount + 4
	}
	return experiment.PromptTemplatePresent, trimmed
}

func runLiveReasoning(ctx context.Context, opts reasoningOptions) int {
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

	return runPreparedLiveReasoning(ctx, client, absArtifact, opts)
}

func runPreparedLiveReasoning(ctx context.Context, client *llamaserver.Client, absArtifact string, opts reasoningOptions) int {
	plan, prepared, identity, initialInfo, code := prepareLiveReasoning(ctx, client, absArtifact, opts)
	if code != exitOK {
		return code
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	var obs []experiment.ReasoningObservation
	if plan.TemplateSupport == experiment.PromptTemplatePresent {
		obs, code = executeLiveReasoning(ctx, client, absArtifact, identity, initialInfo, plan, prepared)
		if code != exitOK {
			return code
		}
	}
	report, err := experiment.NewReasoningReport(plan, obs)
	if err != nil {
		errPrint("could not seal reasoning report", err.Error(), "")
		return exitError
	}
	if !saveTimingJSON(strings.TrimSpace(opts.out), report) {
		return exitError
	}
	return displayReasoning(opts.mode, report)
}

func bindIdleLlamaServerArtifact(
	ctx context.Context, client *llamaserver.Client, absArtifact string,
) (record.ModelIdentity, llamaserver.ProbeInfo, int) {
	name := filepath.Base(absArtifact)
	identity, err := record.NewModelIdentity(name, name, "llama-server", "llama-server", "", absArtifact, 0)
	if err != nil {
		errPrint("could not bind local artifact", err.Error(), "")
		return record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	info, err := client.ProbeInfo(ctx)
	if err != nil {
		errPrint("server probe unavailable", err.Error(), "verify llama-server is reachable and serving the artifact")
		return record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !filepath.IsAbs(info.ModelPath) || filepath.Clean(info.ModelPath) != absArtifact {
		errPrint("server model path differs from --artifact", "", "point --artifact to the exact file served by llama-server")
		return record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !client.AllIdle(ctx) {
		errPrint("server slots are busy or unreadable", "", "wait until every llama-server slot is idle")
		return record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	return identity, info, exitOK
}

func prepareLiveReasoning(
	ctx context.Context, client *llamaserver.Client, absArtifact string, opts reasoningOptions,
) (experiment.ReasoningPlan, []preparedReasoningTask, record.ModelIdentity, llamaserver.ProbeInfo, int) {
	identity, info, code := bindIdleLlamaServerArtifact(ctx, client, absArtifact)
	if code != exitOK {
		return experiment.ReasoningPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, code
	}
	plan, prepared, err := buildLiveReasoningPlan(ctx, client, info, identity.Value, opts)
	if err != nil {
		if ctx.Err() != nil {
			return experiment.ReasoningPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitInterrupt
		}
		errPrint("live reasoning preflight blocked", err.Error(), "")
		return experiment.ReasoningPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	return plan, prepared, identity, info, exitOK
}

func buildLiveReasoningPlan(
	ctx context.Context, client *llamaserver.Client, info llamaserver.ProbeInfo, artifactDigest string, opts reasoningOptions,
) (experiment.ReasoningPlan, []preparedReasoningTask, error) {
	buildSHA, err := autoDigest(info.Build)
	if err != nil {
		return experiment.ReasoningPlan{}, nil, err
	}
	spec, hashes, err := loadPromptRenderCodingSpec()
	if err != nil {
		return experiment.ReasoningPlan{}, nil, err
	}
	prepared, err := buildReasoningTasks(spec, opts.seed, opts.repeats)
	if err != nil {
		return experiment.ReasoningPlan{}, nil, err
	}
	tmplDigest, supported, err := client.TemplateDigest(ctx)
	if err != nil {
		return experiment.ReasoningPlan{}, nil, err
	}
	support := experiment.PromptTemplateMissing
	if supported {
		ok, prepErr := prepareReasoningTaskTokens(ctx, client, info.Context, opts, prepared)
		if prepErr != nil {
			return experiment.ReasoningPlan{}, nil, prepErr
		}
		if ok {
			support = experiment.PromptTemplatePresent
		} else {
			tmplDigest = ""
		}
	}
	if support == experiment.PromptTemplateMissing {
		if err := populateMissingTemplateDisabledTokens(ctx, client, info.Context, opts.numPredict, prepared); err != nil {
			return experiment.ReasoningPlan{}, nil, err
		}
	}
	plan, err := sealReasoningPlan(buildSHA, artifactDigest, info.Context, support, tmplDigest, opts, hashes.TaskSetSHA256, prepared)
	if err != nil {
		return experiment.ReasoningPlan{}, nil, err
	}
	for i := range prepared {
		prepared[i].plan = plan.Tasks[i]
	}
	return plan, prepared, nil
}

func prepareReasoningTaskTokens(
	ctx context.Context, client *llamaserver.Client, ctxLimit int, opts reasoningOptions, prepared []preparedReasoningTask,
) (bool, error) {
	for i := range prepared {
		disIDs, supported, err := renderAndTokenizeThinking(ctx, client, prepared[i].inst.Prompt, "disabled")
		if err != nil || !supported {
			return false, err
		}
		enIDs, supported, err := renderAndTokenizeThinking(ctx, client, prepared[i].inst.Prompt, "enabled")
		if err != nil || !supported {
			return false, err
		}
		if len(disIDs)+opts.numPredict > ctxLimit || len(enIDs)+opts.reasoningBudget > ctxLimit {
			return false, fmt.Errorf("task %s rendered tokens exceed server context %d", prepared[i].plan.TaskID, ctxLimit)
		}
		prepared[i].disIDs = disIDs
		prepared[i].enIDs = enIDs
		prepared[i].plan.DisabledTokenSHA256 = experiment.SealTokensSHA256(disIDs)
		prepared[i].plan.DisabledTokenCount = len(disIDs)
		prepared[i].plan.EnabledTokenSHA256 = experiment.SealTokensSHA256(enIDs)
		prepared[i].plan.EnabledTokenCount = len(enIDs)
	}
	return true, nil
}

func renderAndTokenizeThinking(ctx context.Context, client *llamaserver.Client, prompt, mode string) ([]int, bool, error) {
	rendered, err := client.ApplyTemplate(ctx, prompt, mode)
	if err != nil {
		if errors.Is(err, llamaserver.ErrTemplateUnsupported) {
			return nil, false, nil
		}
		return nil, false, err
	}
	ids, err := client.TokenIDsRendered(ctx, rendered)
	if err != nil {
		return nil, false, err
	}
	return ids, true, nil
}

func populateMissingTemplateDisabledTokens(
	ctx context.Context, client *llamaserver.Client, ctxLimit, numPredict int, prepared []preparedReasoningTask,
) error {
	for i := range prepared {
		prepared[i].disIDs = nil
		prepared[i].enIDs = nil
		prepared[i].plan.EnabledTokenSHA256 = ""
		prepared[i].plan.EnabledTokenCount = 0
		ids, err := client.TokenIDs(ctx, prepared[i].inst.Prompt)
		if err == nil {
			if len(ids)+numPredict > ctxLimit {
				return fmt.Errorf("task %s requires %d tokens, exceeding server context %d", prepared[i].plan.TaskID, len(ids)+numPredict, ctxLimit)
			}
			prepared[i].plan.DisabledTokenSHA256 = experiment.SealTokensSHA256(ids)
			prepared[i].plan.DisabledTokenCount = len(ids)
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if prepared[i].plan.DisabledTokenCount+numPredict > ctxLimit {
			return fmt.Errorf("task %s exceeds server context %d", prepared[i].plan.TaskID, ctxLimit)
		}
	}
	return nil
}

func buildReasoningTasks(spec *eval.Spec, seed uint64, repeats int) ([]preparedReasoningTask, error) {
	selected := make([]eval.CheckSpec, 0, len(spec.Checks))
	for _, cs := range spec.Checks {
		if cs.Need == "reasoning" {
			selected = append(selected, cs)
		}
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].ID < selected[j].ID })
	if len(selected) == 0 {
		return nil, errors.New("no built-in reasoning checks found in battery")
	}
	seedName := "reasoning-" + strconv.FormatUint(seed, 10)
	out := make([]preparedReasoningTask, 0, len(selected)*repeats)
	for rep := range repeats {
		for _, cs := range selected {
			taskID := cs.ID
			if repeats > 1 {
				taskID = cs.ID + "#" + strconv.Itoa(rep+1)
			}
			inst := eval.Generate(cs, eval.InstanceSeed(seedName, cs.ID, rep))
			estCount := max(1, (len(inst.Prompt)+3)/4)
			out = append(out, preparedReasoningTask{
				plan: experiment.ReasoningTaskPlan{
					TaskID:              taskID,
					Need:                cs.Need,
					Family:              cs.Family,
					PromptSHA256:        experiment.OutputDigest(inst.Prompt),
					DisabledTokenSHA256: experiment.OutputDigest("offline:disabled:" + inst.Prompt),
					DisabledTokenCount:  estCount,
				},
				inst: inst,
			})
		}
	}
	return out, nil
}

func sealReasoningPlan(
	buildSHA, artifactDigest string, ctxTokens int, templateSupport, templateSHA string,
	opts reasoningOptions, verifierDigest string, prepared []preparedReasoningTask,
) (experiment.ReasoningPlan, error) {
	plans := make([]experiment.ReasoningTaskPlan, len(prepared))
	for i, item := range prepared {
		plans[i] = item.plan
	}
	return experiment.NewReasoningPlan(experiment.ReasoningPlan{
		ExploratoryOnly:    true,
		ServerBuildSHA256:  buildSHA,
		ArtifactDigest:     artifactDigest,
		Context:            ctxTokens,
		TemplateSupport:    templateSupport,
		TemplateSHA256:     templateSHA,
		DisabledNumPredict: opts.numPredict,
		EnabledNumPredict:  opts.reasoningBudget,
		Sampling:           promptRenderSampling(opts.numPredict),
		VerifierDigest:     verifierDigest,
		Seed:               opts.seed,
		Tasks:              plans,
	})
}

func executeLiveReasoning(
	ctx context.Context, client *llamaserver.Client, absArtifact string,
	identity record.ModelIdentity, initialInfo llamaserver.ProbeInfo,
	plan experiment.ReasoningPlan, prepared []preparedReasoningTask,
) ([]experiment.ReasoningObservation, int) {
	obs := make([]experiment.ReasoningObservation, 0, 2*len(prepared))
	orderIdx := 1
	for _, task := range prepared {
		conds := []string{experiment.ReasoningConditionDisabled, experiment.ReasoningConditionEnabled}
		if task.plan.Order == experiment.ReasoningOrderEnabledFirst {
			slices.Reverse(conds)
		}
		for _, cond := range conds {
			if ctx.Err() != nil {
				return nil, exitInterrupt
			}
			cell, code := runOneReasoningCell(ctx, client, plan, task, cond, orderIdx)
			if code != exitOK {
				return nil, code
			}
			obs = append(obs, cell)
			orderIdx++
		}
	}
	if !verifyPromptRenderEndpointStable(ctx, client, absArtifact, identity, initialInfo) {
		errPrint("discarded reasoning samples", "endpoint or artifact changed during measurement", "start a fresh experiment")
		return nil, exitUnresolved
	}
	return obs, exitOK
}

func runOneReasoningCell(
	ctx context.Context, client *llamaserver.Client, plan experiment.ReasoningPlan,
	task preparedReasoningTask, cond string, orderIdx int,
) (experiment.ReasoningObservation, int) {
	if !client.AllIdle(ctx) {
		errPrint("discarded reasoning samples", "slots became busy or server became unreadable", "retry on an idle llama-server")
		return experiment.ReasoningObservation{}, exitUnresolved
	}
	ids, budget := task.disIDs, plan.DisabledNumPredict
	if cond == experiment.ReasoningConditionEnabled {
		ids, budget = task.enIDs, plan.EnabledNumPredict
	}
	samp := ollama.Sampling{
		Temperature:   plan.Sampling.Temperature,
		TopK:          plan.Sampling.TopK,
		Seed:          plan.Sampling.Seed,
		RepeatPenalty: plan.Sampling.RepeatPenalty,
		NumPredict:    budget,
		NumCtx:        plan.Context,
	}
	comp, err := client.CompleteTokenIDs(ctx, ids, samp)
	if err != nil {
		if ctx.Err() != nil {
			return experiment.ReasoningObservation{}, exitInterrupt
		}
		return experiment.ReasoningObservation{
			TaskID: task.plan.TaskID, Condition: cond, OrderIndex: orderIdx,
			Outcome: "error", VerifierDigest: plan.VerifierDigest, Reason: "completion_failed",
		}, exitOK
	}
	return gradeReasoningCell(plan, task, cond, orderIdx, comp), exitOK
}

func gradeReasoningCell(
	plan experiment.ReasoningPlan, task preparedReasoningTask,
	cond string, orderIdx int, comp llamaserver.TokenCompletion,
) experiment.ReasoningObservation {
	truncated := comp.Truncated || comp.StopType == "limit"
	pass, _ := task.inst.Grade(comp.Content)
	diag := eval.ClassifyReasoningFailure(comp.Content, "", truncated)
	outcome := "fail"
	if pass {
		outcome = "pass"
	}
	obs := experiment.ReasoningObservation{
		TaskID:          task.plan.TaskID,
		Condition:       cond,
		OrderIndex:      orderIdx,
		PredictedTokens: comp.PredictedCount,
		Truncated:       truncated,
		Outcome:         outcome,
		ThinkingChars:   diag.ThinkingChars,
		VerifierDigest:  plan.VerifierDigest,
	}
	if comp.PredictedCount > 0 && comp.PredictedMS > 0 {
		obs.DecodeTPS = float64(comp.PredictedCount) / (comp.PredictedMS / 1000.0)
	}
	if !pass {
		obs.ReasoningDisposition = diag.Disposition
		if diag.Disposition != "" {
			obs.Reason = diag.Disposition
		} else {
			obs.Reason = "semantic_mismatch"
		}
	}
	return obs
}

func writeReasoningPlan(plan experiment.ReasoningPlan, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Reasoning toggle plan (sealed; exploratory only)")
		fmt.Fprintf(os.Stdout, "  template       %s\n", plan.TemplateSupport)
		fmt.Fprintf(os.Stdout, "  budgets        disabled=%d enabled=%d\n", plan.DisabledNumPredict, plan.EnabledNumPredict)
		fmt.Fprintf(os.Stdout, "  tasks          %d\n", len(plan.Tasks))
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}

func displayReasoning(mode string, report experiment.ReasoningReport) int {
	code := exitOK
	if report.Status != experiment.ReasoningStatusCompleted || report.Paired == nil {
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
		fmt.Fprintln(os.Stdout, renderReasoningReport(report))
		return code
	}
}

func renderReasoningReport(report experiment.ReasoningReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Thinking disabled vs bounded enabled (exploratory)   %s\n", report.Plan.PlanSHA256)
	fmt.Fprintf(&b, "  status            %s   template   %s   budgets   %d / %d\n",
		report.Status, report.Plan.TemplateSupport, report.Plan.DisabledNumPredict, report.Plan.EnabledNumPredict)
	fmt.Fprintf(&b, "  thinking_disabled passed=%d/%d tokens=%d starvation=%d unclosed=%d loops=%d\n",
		report.Disabled.Passed, report.Disabled.Total, report.Disabled.TotalPredictedTokens,
		report.Disabled.BudgetStarvation, report.Disabled.UnclosedTraces, report.Disabled.ThinkingLoops)
	fmt.Fprintf(&b, "  thinking_enabled  passed=%d/%d tokens=%d starvation=%d unclosed=%d loops=%d\n",
		report.Enabled.Passed, report.Enabled.Total, report.Enabled.TotalPredictedTokens,
		report.Enabled.BudgetStarvation, report.Enabled.UnclosedTraces, report.Enabled.ThinkingLoops)
	if report.Paired != nil {
		fmt.Fprintf(&b, "  paired            tasks=%d starvation_flipped=%d mcnemar_p=%.4f separable=%v\n",
			report.Paired.PairedTasks, report.Paired.StarvationFlippedToFail,
			report.Paired.McNemarPExact, report.Paired.McNemarSeparable)
		if report.Paired.TokenDeltaHodgesLehmannDelta != nil && report.Paired.TokenDeltaPermutationP != nil {
			fmt.Fprintf(&b, "  token_delta       hodges_lehmann=%.2f perm_p=%.4f separable=%v\n",
				*report.Paired.TokenDeltaHodgesLehmannDelta, *report.Paired.TokenDeltaPermutationP, report.Paired.TokenDeltaPermutationSep)
		}
	}
	fmt.Fprintf(&b, "  summary           %s", report.Summary)
	return b.String()
}
