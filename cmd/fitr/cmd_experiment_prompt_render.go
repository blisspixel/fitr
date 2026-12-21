package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llamaserver"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

type promptRenderOptions struct {
	live           bool
	endpoint       string
	artifact       string
	digest         string
	buildDigest    string
	templateDigest string
	ctxTokens      int
	plainTokens    int
	chatTokens     int
	thinking       string
	numPredict     int
	seed           uint64
	planOut        string
	out            string
	mode           string
}

type preparedRenderTask struct {
	spec     eval.ExecSpec
	plan     experiment.PromptRenderTaskPlan
	plainIDs []int
	chatIDs  []int
}

func runExperimentPromptRender(ctx context.Context, args []string) int {
	opts, code, ok := parsePromptRenderFlags(args)
	if !ok {
		return code
	}
	if opts.live {
		return runLivePromptRender(ctx, opts)
	}
	if opts.endpoint != "" || opts.out != "" {
		errPrint("--endpoint and --out require --live", "", "add --live or use --plan-out for an offline plan")
		return exitUsage
	}
	return offlinePromptRenderPlan(opts)
}

func parsePromptRenderFlags(args []string) (promptRenderOptions, int, bool) {
	fs := commandFlags("experiment prompt-render")
	var opts promptRenderOptions
	fs.BoolVar(&opts.live, "live", false, "measure a local llama-server with plain and templated token IDs")
	fs.StringVar(&opts.endpoint, "endpoint", "", "literal loopback llama-server URL")
	fs.StringVar(&opts.artifact, "artifact", "", "local model file reported by the server")
	fs.StringVar(&opts.digest, "digest", "", "declared artifact SHA-256 digest for offline planning")
	fs.StringVar(&opts.buildDigest, "build-digest", "", "declared server build SHA-256 digest for offline planning")
	fs.StringVar(&opts.templateDigest, "template-digest", "", "optional chat template SHA-256 digest for offline planning")
	fs.IntVar(&opts.ctxTokens, "ctx", 8192, "context size in tokens")
	fs.IntVar(&opts.plainTokens, "plain-tokens", 64, "declared plain token count for offline planning")
	fs.IntVar(&opts.chatTokens, "chat-tokens", 96, "declared chat token count for offline planning")
	fs.StringVar(&opts.thinking, "thinking", experiment.PromptThinkingDisabled, "disabled|enabled|default")
	fs.IntVar(&opts.numPredict, "num-predict", 700, "maximum generated tokens per coding trial")
	fs.Uint64Var(&opts.seed, "seed", 7, "deterministic counterbalancing seed")
	fs.StringVar(&opts.planOut, "plan-out", "", "optional path to write sealed prompt-render plan JSON (mode 0600)")
	fs.StringVar(&opts.out, "out", "", "live report JSON path (mode 0600)")
	fs.StringVar(&opts.mode, "display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return opts, code, false
	}
	if fs.NArg() != 0 || !render.ValidMode(opts.mode) {
		errPrint("invalid prompt-render arguments", "",
			"fitr experiment prompt-render --live --endpoint URL --artifact FILE [--thinking disabled] --out FILE")
		return opts, exitUsage, false
	}
	return opts, exitOK, true
}

func offlinePromptRenderPlan(opts promptRenderOptions) int {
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
		errPrint("could not load coding spec", err.Error(), "")
		return exitError
	}
	support := experiment.PromptTemplateMissing
	if strings.TrimSpace(opts.templateDigest) != "" {
		support = experiment.PromptTemplatePresent
	}
	tasks, err := buildOfflineRenderTasks(spec, opts, support)
	if err != nil {
		errPrint("invalid prompt-render task", err.Error(), "")
		return exitUsage
	}
	plan, err := experiment.NewPromptRenderPlan(experiment.PromptRenderPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: strings.TrimSpace(opts.buildDigest),
		ArtifactDigest:    artifactDigest,
		Context:           opts.ctxTokens,
		Thinking:          opts.thinking,
		TemplateSupport:   support,
		TemplateSHA256:    strings.TrimSpace(opts.templateDigest),
		Sampling:          promptRenderSampling(opts.numPredict),
		VerifierDigest:    hashes.TaskSetSHA256,
		Seed:              opts.seed,
		Tasks:             tasks,
	})
	if err != nil {
		errPrint("invalid prompt-render plan", err.Error(), "")
		return exitUsage
	}
	if err := checkUniqueNewDestinations(opts.planOut, ""); err != nil {
		errPrint("invalid output path", err.Error(), "choose a new writable file path")
		return exitUsage
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	return writePromptRenderPlan(plan, render.Resolve(opts.mode))
}

func resolveOfflineArtifactDigest(artifactPath, declaredDigest string) (string, error) {
	if d := strings.TrimSpace(declaredDigest); d != "" {
		return d, nil
	}
	if strings.TrimSpace(artifactPath) == "" {
		return "", errors.New("artifact digest is required")
	}
	abs, err := filepath.Abs(artifactPath)
	if err != nil {
		return "", err
	}
	name := filepath.Base(abs)
	id, err := record.NewModelIdentity(name, name, "llama-server", "llama-server", "", abs, 0)
	if err != nil {
		return "", err
	}
	return id.Value, nil
}

func buildOfflineRenderTasks(spec *eval.Spec, opts promptRenderOptions, support string) ([]experiment.PromptRenderTaskPlan, error) {
	var tasks []experiment.PromptRenderTaskPlan
	for _, item := range []eval.ExecSpec{spec.CodeWrite, spec.CodeFix} {
		prompt, err := eval.RenderPrompt(item.Prompt, item.Files)
		if err != nil {
			return nil, err
		}
		tp := experiment.PromptRenderTaskPlan{
			TaskID:           item.ID,
			PromptSHA256:     experiment.OutputDigest(prompt),
			PlainTokenSHA256: experiment.OutputDigest("plain:" + item.ID),
			PlainTokenCount:  opts.plainTokens,
		}
		if support == experiment.PromptTemplatePresent {
			tp.ChatTokenSHA256 = experiment.OutputDigest("chat:" + item.ID)
			tp.ChatTokenCount = opts.chatTokens
		}
		tasks = append(tasks, tp)
	}
	return tasks, nil
}

func runLivePromptRender(ctx context.Context, opts promptRenderOptions) int {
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

	plan, prepared, identity, initialInfo, code := prepareLivePromptRender(ctx, client, absArtifact, opts)
	if code != exitOK {
		return code
	}
	if !saveTimingJSON(strings.TrimSpace(opts.planOut), plan) {
		return exitError
	}
	obs, code := executeLivePromptRender(ctx, client, absArtifact, identity, initialInfo, plan, prepared)
	if code != exitOK {
		return code
	}
	report, err := experiment.AnalyzePromptRender(plan, obs)
	if err != nil {
		errPrint("could not analyze prompt-render evidence", err.Error(), "")
		return exitError
	}
	if !saveTimingJSON(strings.TrimSpace(opts.out), report) {
		return exitError
	}
	return displayPromptRender(opts.mode, report)
}

func prepareLivePromptRender(
	ctx context.Context, client *llamaserver.Client, absArtifact string, opts promptRenderOptions,
) (experiment.PromptRenderPlan, []preparedRenderTask, record.ModelIdentity, llamaserver.ProbeInfo, int) {
	name := filepath.Base(absArtifact)
	identity, err := record.NewModelIdentity(name, name, "llama-server", "llama-server", "", absArtifact, 0)
	if err != nil {
		errPrint("could not bind local artifact", err.Error(), "")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	info, err := client.ProbeInfo(ctx)
	if err != nil {
		errPrint("server probe unavailable", err.Error(), "verify llama-server is reachable and serving the artifact")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !filepath.IsAbs(info.ModelPath) || filepath.Clean(info.ModelPath) != absArtifact {
		errPrint("server model path differs from --artifact", "", "point --artifact to the exact file served by llama-server")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	if !client.AllIdle(ctx) {
		errPrint("server slots are busy or unreadable", "", "wait until every llama-server slot is idle")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	spec, hashes, err := loadPromptRenderCodingSpec()
	if err != nil {
		errPrint("could not load coding spec", err.Error(), "")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitError
	}
	plan, prepared, err := buildLivePromptRenderPlan(ctx, client, identity, info, spec, hashes.TaskSetSHA256, opts)
	if err != nil {
		if ctx.Err() != nil {
			return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitInterrupt
		}
		errPrint("live prompt-render preflight blocked", err.Error(), "")
		return experiment.PromptRenderPlan{}, nil, record.ModelIdentity{}, llamaserver.ProbeInfo{}, exitUnresolved
	}
	return plan, prepared, identity, info, exitOK
}

func buildLivePromptRenderPlan(
	ctx context.Context, client *llamaserver.Client, identity record.ModelIdentity,
	info llamaserver.ProbeInfo, spec *eval.Spec, verifierDigest string, opts promptRenderOptions,
) (experiment.PromptRenderPlan, []preparedRenderTask, error) {
	buildSHA, err := autoDigest(info.Build)
	if err != nil {
		return experiment.PromptRenderPlan{}, nil, err
	}
	tmplDigest, tmplSupported, err := client.TemplateDigest(ctx)
	if err != nil {
		return experiment.PromptRenderPlan{}, nil, err
	}
	prepared, err := tokenizeRenderTasks(ctx, client, []eval.ExecSpec{spec.CodeWrite, spec.CodeFix}, opts.thinking, &tmplSupported)
	if err != nil {
		return experiment.PromptRenderPlan{}, nil, err
	}
	taskPlans := make([]experiment.PromptRenderTaskPlan, 0, len(prepared))
	for _, item := range prepared {
		maxIn := len(item.plainIDs)
		if len(item.chatIDs) > maxIn {
			maxIn = len(item.chatIDs)
		}
		if maxIn+opts.numPredict > info.Context {
			return experiment.PromptRenderPlan{}, nil, fmt.Errorf("task %s requires %d tokens, exceeding server context %d", item.spec.ID, maxIn+opts.numPredict, info.Context)
		}
		taskPlans = append(taskPlans, item.plan)
	}
	support := experiment.PromptTemplateMissing
	if tmplSupported {
		support = experiment.PromptTemplatePresent
	} else {
		tmplDigest = ""
	}
	plan, err := experiment.NewPromptRenderPlan(experiment.PromptRenderPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: buildSHA,
		ArtifactDigest:    identity.Value,
		Context:           info.Context,
		Thinking:          opts.thinking,
		TemplateSupport:   support,
		TemplateSHA256:    tmplDigest,
		Sampling:          promptRenderSampling(opts.numPredict),
		VerifierDigest:    verifierDigest,
		Seed:              opts.seed,
		Tasks:             taskPlans,
	})
	if err != nil {
		return experiment.PromptRenderPlan{}, nil, err
	}
	for i := range prepared {
		prepared[i].plan = plan.Tasks[i]
	}
	return plan, prepared, nil
}

func tokenizeRenderTasks(
	ctx context.Context, client *llamaserver.Client, specs []eval.ExecSpec,
	thinking string, tmplSupported *bool,
) ([]preparedRenderTask, error) {
	prepared := make([]preparedRenderTask, 0, len(specs))
	unsupportedCount := 0
	for _, item := range specs {
		prompt, err := eval.RenderPrompt(item.Prompt, item.Files)
		if err != nil {
			return nil, err
		}
		plainIDs, err := client.TokenIDs(ctx, prompt)
		if err != nil {
			return nil, err
		}
		tp := experiment.PromptRenderTaskPlan{
			TaskID:           item.ID,
			PromptSHA256:     experiment.OutputDigest(prompt),
			PlainTokenSHA256: experiment.SealTokensSHA256(plainIDs),
			PlainTokenCount:  len(plainIDs),
		}
		chatIDs, supported, err := tokenizeChatTemplate(ctx, client, prompt, thinking, *tmplSupported)
		if err != nil {
			return nil, err
		}
		if *tmplSupported && !supported {
			unsupportedCount++
		} else if len(chatIDs) > 0 {
			tp.ChatTokenSHA256 = experiment.SealTokensSHA256(chatIDs)
			tp.ChatTokenCount = len(chatIDs)
		}
		prepared = append(prepared, preparedRenderTask{spec: item, plan: tp, plainIDs: plainIDs, chatIDs: chatIDs})
	}
	if unsupportedCount > 0 {
		if unsupportedCount != len(specs) {
			return nil, errors.New("chat template failed inconsistently across tasks")
		}
		*tmplSupported = false
		for i := range prepared {
			prepared[i].chatIDs = nil
			prepared[i].plan.ChatTokenSHA256 = ""
			prepared[i].plan.ChatTokenCount = 0
		}
	}
	return prepared, nil
}

func tokenizeChatTemplate(
	ctx context.Context, client *llamaserver.Client, prompt, thinking string, tmplSupported bool,
) ([]int, bool, error) {
	if !tmplSupported {
		return nil, false, nil
	}
	rendered, err := client.ApplyTemplate(ctx, prompt, thinking)
	if errors.Is(err, llamaserver.ErrTemplateUnsupported) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	ids, err := client.TokenIDsRendered(ctx, rendered)
	if err != nil {
		return nil, false, err
	}
	return ids, true, nil
}

func executeLivePromptRender(
	ctx context.Context, client *llamaserver.Client, absArtifact string,
	identity record.ModelIdentity, initialInfo llamaserver.ProbeInfo,
	plan experiment.PromptRenderPlan, prepared []preparedRenderTask,
) ([]experiment.PromptRenderObservation, int) {
	samp := ollama.Sampling{
		Temperature:   plan.Sampling.Temperature,
		TopK:          plan.Sampling.TopK,
		Seed:          plan.Sampling.Seed,
		RepeatPenalty: plan.Sampling.RepeatPenalty,
		NumPredict:    plan.Sampling.NumPredict,
		NumCtx:        plan.Context,
	}
	obs := make([]experiment.PromptRenderObservation, 0, 2*len(prepared))
	orderIdx := 1
	for _, task := range prepared {
		conditions := []string{experiment.PromptConditionPlain, experiment.PromptConditionChat}
		if task.plan.Order == experiment.PromptOrderChatFirst {
			slices.Reverse(conditions)
		}
		for _, cond := range conditions {
			if ctx.Err() != nil {
				return nil, exitInterrupt
			}
			cell, ok := runOneRenderCell(ctx, client, plan, task, cond, orderIdx, samp)
			if !ok {
				if ctx.Err() != nil {
					return nil, exitInterrupt
				}
				errPrint("discarded prompt-render samples", "slots became busy or server became unreadable", "retry on an idle llama-server")
				return nil, exitUnresolved
			}
			obs = append(obs, cell)
			orderIdx++
		}
	}
	if !verifyPromptRenderEndpointStable(ctx, client, absArtifact, identity, initialInfo) {
		errPrint("discarded prompt-render samples", "endpoint or artifact changed during measurement", "start a fresh experiment")
		return nil, exitUnresolved
	}
	return obs, exitOK
}

func runOneRenderCell(
	ctx context.Context, client *llamaserver.Client, plan experiment.PromptRenderPlan,
	task preparedRenderTask, cond string, orderIdx int, samp ollama.Sampling,
) (experiment.PromptRenderObservation, bool) {
	base := experiment.PromptRenderObservation{
		TaskID:         task.spec.ID,
		Condition:      cond,
		OrderIndex:     orderIdx,
		StopType:       "none",
		Outcome:        "unavailable",
		VerifierDigest: plan.VerifierDigest,
	}
	if cond == experiment.PromptConditionChat && plan.TemplateSupport == experiment.PromptTemplateMissing {
		base.Reason = "template_unsupported"
		return base, true
	}
	if !client.AllIdle(ctx) {
		return base, false
	}
	ids := task.plainIDs
	if cond == experiment.PromptConditionChat {
		ids = task.chatIDs
	}
	comp, err := client.CompleteTokenIDs(ctx, ids, samp)
	if err != nil {
		if ctx.Err() != nil {
			return base, false
		}
		base.Outcome = "error"
		base.Reason = "completion_failed"
		return base, true
	}
	base.PromptTokens = comp.PromptTokens
	base.PredictedTokens = comp.PredictedCount
	base.CacheKnown = comp.CacheKnown
	base.CachedTokens = comp.CachedTokens
	base.Truncated = comp.Truncated
	base.StopType = comp.StopType
	base.OutputBudgetExhausted = comp.StopType == "limit"

	workDir, mkErr := os.MkdirTemp("", "fitr-prompt-render-*")
	if mkErr != nil {
		base.Outcome = "error"
		base.Reason = "fixture_tmpdir_failed"
		return base, true
	}
	defer os.RemoveAll(workDir)

	graded, gradeErr := eval.GradeExecText(eval.WithIsolatedExecution(ctx), task.spec, workDir, comp.Content)
	base.Outcome = mapExecOutcomeToPromptRender(graded.Outcome)
	if gradeErr != nil && graded.Outcome == "" {
		base.Outcome = "error"
	}
	if graded.Outcome == eval.OutcomeInconclusive && graded.Detail != "" {
		base.Reason = "unextracted_or_inconclusive"
	} else if base.OutputBudgetExhausted && !graded.Pass {
		base.Reason = "output_limit_exhausted"
	}
	return base, true
}

func verifyPromptRenderEndpointStable(
	ctx context.Context, client *llamaserver.Client, absArtifact string,
	identity record.ModelIdentity, initial llamaserver.ProbeInfo,
) bool {
	if ctx.Err() != nil {
		return false
	}
	name := filepath.Base(absArtifact)
	currentID, err := record.NewModelIdentity(name, name, "llama-server", "llama-server", "", absArtifact, 0)
	if err != nil || currentID != identity {
		return false
	}
	info, err := client.ProbeInfo(ctx)
	return err == nil && info == initial && client.AllIdle(ctx)
}

func mapExecOutcomeToPromptRender(outcome eval.Outcome) string {
	switch outcome {
	case eval.OutcomePass:
		return "pass"
	case eval.OutcomeFail:
		return "fail"
	case eval.OutcomeInconclusive:
		return "inconclusive"
	case eval.OutcomeSkipped:
		return "skipped"
	case eval.OutcomeError:
		return "error"
	default:
		return "unavailable"
	}
}

func loadPromptRenderCodingSpec() (*eval.Spec, eval.BuiltinDefinitionHashes, error) {
	spec, err := eval.LoadSpec()
	if err != nil {
		return nil, eval.BuiltinDefinitionHashes{}, err
	}
	hashes, err := eval.BuiltinHashes()
	if err != nil {
		return nil, eval.BuiltinDefinitionHashes{}, err
	}
	return spec, hashes, nil
}

func promptRenderSampling(numPredict int) experiment.PromptRenderSampling {
	s := ollama.Deterministic(numPredict, 0)
	return experiment.PromptRenderSampling{
		Temperature:   s.Temperature,
		TopK:          s.TopK,
		Seed:          s.Seed,
		RepeatPenalty: s.RepeatPenalty,
		NumPredict:    numPredict,
	}
}

func checkUniqueNewDestinations(planOut, reportOut string) error {
	var last string
	for _, dst := range []string{planOut, reportOut} {
		dst = strings.TrimSpace(dst)
		if dst == "" {
			continue
		}
		abs, err := filepath.Abs(dst)
		if err != nil || strings.EqualFold(abs, last) {
			return errors.New("use distinct plan and report paths")
		}
		if _, err := os.Lstat(abs); !os.IsNotExist(err) {
			return errors.New("destination path already exists")
		}
		last = abs
	}
	return nil
}

func writePromptRenderPlan(plan experiment.PromptRenderPlan, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Prompt rendering plan (sealed; exploratory only)")
		fmt.Fprintf(os.Stdout, "  thinking       %s\n", plan.Thinking)
		fmt.Fprintf(os.Stdout, "  template       %s\n", plan.TemplateSupport)
		fmt.Fprintf(os.Stdout, "  context        %d\n", plan.Context)
		fmt.Fprintf(os.Stdout, "  tasks          %d\n", len(plan.Tasks))
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}

func displayPromptRender(mode string, report experiment.PromptRenderReport) int {
	switch render.Resolve(mode) {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(report)
	default:
		fmt.Fprintln(os.Stdout, renderPromptRenderReport(report))
		return exitOK
	}
}

func renderPromptRenderReport(report experiment.PromptRenderReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Prompt rendering comparison (exploratory)   %s\n", report.Plan.PlanSHA256)
	fmt.Fprintf(&b, "  thinking   %s   template   %s   context   %d   num_predict   %d\n",
		report.Plan.Thinking, report.Plan.TemplateSupport, report.Plan.Context, report.Plan.Sampling.NumPredict)
	for _, obs := range report.Observations {
		fmt.Fprintf(&b, "  #%d  %-10s  %-13s  %-12s  in=%d out=%d stop=%s cache=%d/%v\n",
			obs.OrderIndex, obs.TaskID, obs.Condition, obs.Outcome,
			obs.PromptTokens, obs.PredictedTokens, obs.StopType, obs.CachedTokens, obs.CacheKnown)
	}
	if report.Paired != nil {
		fmt.Fprintf(&b, "  paired     tasks=%d both_pass=%d both_fail=%d plain_only=%d chat_only=%d mcnemar_p=%.4f separable=%v\n",
			report.Paired.PairedTasks, report.Paired.BothPass, report.Paired.BothFail,
			report.Paired.PlainOnlyPass, report.Paired.ChatOnlyPass,
			report.Paired.McNemarPExact, report.Paired.McNemarSeparable)
		if report.Paired.OrderAsymmetryNote != "" {
			fmt.Fprintf(&b, "  order_note %s\n", report.Paired.OrderAsymmetryNote)
		}
	}
	fmt.Fprintf(&b, "  summary    %s", report.Summary)
	return b.String()
}
