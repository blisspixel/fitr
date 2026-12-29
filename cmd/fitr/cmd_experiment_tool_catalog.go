package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/render"
)

type toolCatalogOptions struct {
	model         string
	catalogPath   string
	declaredCtx   int
	outputReserve int
	trialsPerArm  int
	seed          uint64
	noBaseline    bool
	backend       string
	outPath       string
	planOnly      bool
	mode          string
	liveFlags     bool
}

func cmdExperimentToolCatalog(ctx context.Context, args []string) int {
	opts, code, ok := parseToolCatalogFlags(args)
	if !ok {
		return code
	}
	if opts.catalogPath == "" && experimentBundlePath(opts.model) {
		return reopenToolCatalogReport(opts)
	}
	if strings.TrimSpace(opts.catalogPath) == "" {
		errPrint("tool-catalog experiment needs --catalog PATH", "",
			"fitr experiment tool-catalog <model> --catalog tools.json --ctx 32768")
		return exitUsage
	}
	if err := eval.VerifyToolCatalogGraders(); err != nil {
		errPrint("tool-catalog grader self-test failed: "+err.Error(), "", "")
		return exitError
	}
	catalog, err := experiment.LoadToolCatalog(opts.catalogPath)
	if err != nil {
		errPrint("could not load saved MCP catalog: "+err.Error(), opts.catalogPath,
			"pass a joined MCP tools/list JSON file with no nextCursor")
		return exitError
	}
	if opts.planOnly {
		return finishPlannedToolCatalog(opts, catalog)
	}
	backend, code := resolveToolCatalogBackend(ctx, opts)
	if code != exitOK {
		return code
	}
	return executeToolCatalogLive(ctx, backend, opts, catalog)
}

func parseToolCatalogFlags(args []string) (toolCatalogOptions, int, bool) {
	fs := commandFlags("experiment tool-catalog")
	catalogPath := fs.String("catalog", "", "saved MCP tools/list JSON file (never written to reports)")
	declaredCtx := fs.Int("ctx", 8192, "declared context tokens enforced with truncate:false and shift:false")
	outputReserve := fs.Int("output-reserve", experiment.DefaultToolCatalogOutReserve, "output token reserve per turn")
	trialsPerArm := fs.Int("k", experiment.DefaultToolCatalogTrialsPerArm, "trials per arm (1..32)")
	seed := fs.Uint64("seed", 7, "deterministic generator seed")
	noBaseline := fs.Bool("no-baseline", false, "skip the 12-tool generated baseline_fanout control arm")
	backend := fs.String("backend", "ollama", "serving backend (ollama enforces truncate:false and shift:false)")
	outPath := fs.String("out", "", "write sealed JSON report to PATH (mode 0600)")
	planOnly := fs.Bool("plan-only", false, "validate catalog and seal plan without calling a runtime")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return toolCatalogOptions{}, code, false
	}
	if !render.ValidMode(*mode) || fs.NArg() != 1 {
		errPrint("invalid experiment tool-catalog arguments", "",
			"fitr experiment tool-catalog <model> --catalog tools.json --ctx 32768")
		return toolCatalogOptions{}, exitUsage, false
	}
	var live bool
	fs.Visit(func(f *flag.Flag) {
		live = live || f.Name != "display"
	})
	return toolCatalogOptions{
		model: fs.Arg(0), catalogPath: *catalogPath, declaredCtx: *declaredCtx,
		outputReserve: *outputReserve, trialsPerArm: *trialsPerArm, seed: *seed,
		noBaseline: *noBaseline, backend: *backend, outPath: *outPath,
		planOnly: *planOnly, mode: *mode, liveFlags: live,
	}, exitOK, true
}

func reopenToolCatalogReport(opts toolCatalogOptions) int {
	if opts.liveFlags {
		errPrint("live tool-catalog flags cannot be applied to a saved report", opts.model,
			"remove live flags or pass --catalog for a new run")
		return exitUsage
	}
	raw, err := boundedio.ReadFile(opts.model, maxTimingReportBytes)
	if err != nil {
		errPrint("could not read tool-catalog report", "", "use a readable regular file up to 1 MiB")
		return exitError
	}
	report, err := experiment.ReplayToolCatalogReport(raw)
	if err != nil {
		errPrint("invalid or tampered tool-catalog report: "+err.Error(), opts.model,
			"pass a report written by fitr experiment tool-catalog --out FILE")
		return exitError
	}
	return displayToolCatalogReport(opts.mode, report)
}

func finishPlannedToolCatalog(opts toolCatalogOptions, catalog experiment.ParsedToolCatalog) int {
	plan, err := experiment.NewToolCatalogPlan(experiment.ToolCatalogPlanSpec{
		Model:           normalizeModelRef(opts.model),
		Backend:         opts.backend,
		DeclaredContext: opts.declaredCtx,
		OutputReserve:   opts.outputReserve,
		TrialsPerArm:    opts.trialsPerArm,
		Seed:            opts.seed,
		IncludeBaseline: !opts.noBaseline,
		Catalog:         catalog.Summary,
	})
	if err != nil {
		errPrint("could not seal tool-catalog plan: "+err.Error(), "", "check --ctx, --output-reserve, and -k")
		return exitUsage
	}
	report, err := experiment.DeriveToolCatalogReport(plan, nil)
	if err != nil {
		errPrint("could not build planned tool-catalog report: "+err.Error(), "", "")
		return exitError
	}
	if code := writeToolCatalogReportOut(opts.outPath, report); code != exitOK {
		return code
	}
	return displayToolCatalogReport(opts.mode, report)
}

func resolveToolCatalogBackend(ctx context.Context, opts toolCatalogOptions) (llm.Backend, int) {
	model := normalizeModelRef(opts.model)
	b, code := newBackend(ctx, model, opts.backend, false)
	if code != exitOK {
		return nil, code
	}
	client, ok := b.(*ollama.Client)
	if !ok {
		errPrint("tool-catalog requires the Ollama backend for truncate:false and shift:false",
			fmt.Sprintf("resolved runtime is %q, which cannot enforce the non-truncation policy", b.Name()),
			"start Ollama and re-run with --backend ollama, or use --plan-only")
		return nil, exitUsage
	}
	client.ContextPolicy = ollama.PreserveContextV1
	return client, exitOK
}

func executeToolCatalogLive(
	ctx context.Context, b llm.Backend, opts toolCatalogOptions, catalog experiment.ParsedToolCatalog,
) int {
	model := normalizeModelRef(opts.model)
	plan, err := experiment.NewToolCatalogPlan(experiment.ToolCatalogPlanSpec{
		Model:           model,
		Backend:         b.Name(),
		DeclaredContext: opts.declaredCtx,
		OutputReserve:   opts.outputReserve,
		TrialsPerArm:    opts.trialsPerArm,
		Seed:            opts.seed,
		IncludeBaseline: !opts.noBaseline,
		Catalog:         catalog.Summary,
	})
	if err != nil {
		errPrint("could not seal tool-catalog plan: "+err.Error(), "", "check --ctx, --output-reserve, and -k")
		return exitUsage
	}
	trials, err := runToolCatalogTrials(ctx, b, plan, catalog.Tools)
	if err != nil {
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "\ninterrupted")
			return exitInterrupt
		}
		errPrint("tool-catalog experiment failed: "+err.Error(), "", "")
		return exitError
	}
	report, err := experiment.DeriveToolCatalogReport(plan, trials)
	if err != nil {
		errPrint("could not derive tool-catalog report: "+err.Error(), "", "")
		return exitError
	}
	if code := writeToolCatalogReportOut(opts.outPath, report); code != exitOK {
		return code
	}
	return displayToolCatalogReport(opts.mode, report)
}

func runToolCatalogTrials(
	ctx context.Context, b llm.Backend, plan experiment.ToolCatalogPlan, catalogTools []ollama.Tool,
) ([]experiment.ToolCatalogTrial, error) {
	trials := make([]experiment.ToolCatalogTrial, 0, len(plan.Arms)*plan.TrialsPerArm)
	for _, arm := range plan.Arms {
		for idx := 1; idx <= plan.TrialsPerArm; idx++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			seed := plan.Seed + uint64(idx-1)
			inst, err := buildToolCatalogInstance(arm, seed, catalogTools)
			if err != nil {
				return nil, err
			}
			tr := runOneToolCatalogTrial(ctx, b, plan, arm, idx, seed, inst)
			trials = append(trials, tr)
		}
	}
	return trials, nil
}

func buildToolCatalogInstance(arm string, seed uint64, catalogTools []ollama.Tool) (eval.Instance, error) {
	switch arm {
	case experiment.ToolCatalogArmBaseline:
		return eval.BuildBaselineFanoutInstance(seed), nil
	case experiment.ToolCatalogArmSelection:
		return eval.BuildCatalogFanoutInstance(seed, catalogTools)
	case experiment.ToolCatalogArmRestraint:
		return eval.BuildCatalogRestraintInstance(seed, catalogTools)
	default:
		return eval.Instance{}, fmt.Errorf("unknown tool-catalog arm %q", arm)
	}
}

func runOneToolCatalogTrial(
	ctx context.Context, b llm.Backend, plan experiment.ToolCatalogPlan,
	arm string, idx int, seed uint64, inst eval.Instance,
) experiment.ToolCatalogTrial {
	started := time.Now()
	msg, metrics, err := b.Chat(ctx, plan.Model, []ollama.Message{{Role: "user", Content: inst.Prompt}}, inst.Tools, plan.Sampling)
	wall := math.Round(time.Since(started).Seconds()*1000) / 1000
	tr := experiment.ToolCatalogTrial{
		Arm:         arm,
		TrialIndex:  idx,
		Seed:        seed,
		WallSeconds: wall,
	}
	if err != nil {
		disp, promptToks, nctx := experiment.ClassifyToolCatalogError(err)
		tr.Disposition = disp
		tr.PromptTokens = promptToks
		tr.RuntimeNCtx = nctx
		return tr
	}
	if metrics.PromptTokens > 0 {
		tr.PromptTokens = new(metrics.PromptTokens)
	}
	if metrics.EvalCount >= 0 {
		tr.OutputTokens = new(metrics.EvalCount)
	}
	if metrics.CacheKnown && metrics.CachedTokens >= 0 {
		tr.CachedTokens = new(metrics.CachedTokens)
	}
	passed, detail := inst.GradeCall(msg)
	if passed {
		tr.Disposition = experiment.ToolCatalogDispPassed
		return tr
	}
	tr.Disposition = experiment.ToolCatalogDispFailed
	tr.FailureMode = eval.ClassifyToolFailureMode(detail)
	return tr
}

func writeToolCatalogReportOut(outPath string, report experiment.ToolCatalogReport) int {
	if strings.TrimSpace(outPath) == "" {
		return exitOK
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		errPrint("could not marshal tool-catalog report: "+err.Error(), "", "")
		return exitError
	}
	if err := atomicfile.Write(outPath, append(raw, '\n'), 0o600); err != nil {
		errPrint("could not write tool-catalog report: "+err.Error(), "", "")
		return exitError
	}
	return exitOK
}

func displayToolCatalogReport(mode string, report experiment.ToolCatalogReport) int {
	switch render.Resolve(mode) {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint("could not encode tool-catalog report: "+err.Error(), "", "")
			return exitError
		}
	default:
		writeToolCatalogText(report)
	}
	return toolCatalogExitCode(report.Status)
}

func toolCatalogExitCode(status string) int {
	switch status {
	case experiment.ToolCatalogStatusPass, experiment.ToolCatalogStatusPlanned:
		return exitOK
	case experiment.ToolCatalogStatusDegraded:
		return exitGates
	case experiment.ToolCatalogStatusContextLimit, experiment.ToolCatalogStatusSchemaIncompat, experiment.ToolCatalogStatusInconclusive:
		return exitUnresolved
	default:
		return exitError
	}
}

func writeToolCatalogText(report experiment.ToolCatalogReport) {
	fmt.Fprintf(os.Stdout, "TOOL CATALOG  %s  [%s]\n", terminalText(report.Plan.Model), strings.ToUpper(report.Status))
	fmt.Fprintf(os.Stdout, "  catalog     %s (%d tools, %d schema bytes)\n",
		report.Plan.Catalog.CatalogSHA256, report.Plan.Catalog.ToolCount, report.Plan.Catalog.SchemaBytes)
	if report.Plan.Catalog.ComplexSchemaToolCount > 0 {
		fmt.Fprintf(os.Stdout, "  schemas     %d tool(s) use JSON Schema 2020-12 keywords: %s\n",
			report.Plan.Catalog.ComplexSchemaToolCount, strings.Join(report.Plan.Catalog.ComplexSchemaKeywords, ", "))
	}
	fmt.Fprintf(os.Stdout, "  context     declared=%d  reserve=%d  policy=%s\n",
		report.Plan.DeclaredContext, report.Plan.OutputReserve, report.Plan.ContextPolicy)
	fmt.Fprintf(os.Stdout, "  plan        %s\n", report.Plan.PlanSHA256)
	for _, arm := range report.Arms {
		writeToolCatalogArmLine(arm)
	}
	fmt.Fprintf(os.Stdout, "  advice      %s\n", report.ContextAdvice.Advice)
	fmt.Fprintf(os.Stdout, "  scope       %s\n", report.ScopeLimit)
}

func writeToolCatalogArmLine(arm experiment.ToolCatalogArmSummary) {
	line := fmt.Sprintf("  %-18s graded=%d/%d  pass=%d  fail=%d",
		arm.Arm, arm.GradedTrials, arm.PlannedTrials, arm.Passed, arm.Failed)
	if arm.PassRate != nil && arm.WilsonLow != nil && arm.WilsonHigh != nil {
		line += fmt.Sprintf("  rate=%.1f%% [%.1f%%, %.1f%%]",
			*arm.PassRate*100, *arm.WilsonLow*100, *arm.WilsonHigh*100)
	}
	if arm.PromptTokensMedian != nil {
		line += fmt.Sprintf("  prompt_med=%d", *arm.PromptTokensMedian)
	}
	if arm.ContextLimits > 0 {
		line += fmt.Sprintf("  context_limits=%d", arm.ContextLimits)
	}
	if arm.SchemaIncompatible > 0 {
		line += fmt.Sprintf("  schema_incompat=%d", arm.SchemaIncompatible)
	}
	if arm.TransportFaults > 0 {
		line += fmt.Sprintf("  faults=%d", arm.TransportFaults)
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

func replayToolCatalogReport(raw []byte) (experiment.ToolCatalogReport, bool) {
	rep, err := experiment.ReplayToolCatalogReport(raw)
	return rep, err == nil
}
