package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/llm"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/render"
)

const (
	prefixExperimentSchema   = "fitr.experiment.prefix.v1"
	maxPrefixContentBytes    = 64 << 20
	defaultPrefixTaskReserve = 512
	defaultPrefixOutReserve  = 512
)

type prefixExperimentReport struct {
	Schema               string                                `json:"schema"`
	Model                string                                `json:"model"`
	Backend              string                                `json:"backend,omitempty"`
	Seed                 uint64                                `json:"seed"`
	Repeats              int                                   `json:"repeats"`
	Prefix               eval.PrefixPairSpec                   `json:"prefix"`
	Families             []pairedPrefixFamilyReport            `json:"families"`
	ComponentSummary     []experiment.ToolComponentDepthReport `json:"component_summary,omitempty"`
	GraderSelfTestPassed bool                                  `json:"grader_self_test_passed,omitempty"`
	Regressed            []string                              `json:"regressed_families,omitempty"`
	Note                 string                                `json:"note"`
	PlanSealed           bool                                  `json:"plan_sealed"`
}

type pairedPrefixFamilyReport struct {
	Family             string `json:"family"`
	ShortPass          int    `json:"short_pass"`
	ShortTotal         int    `json:"short_total"`
	ShortFaults        int    `json:"short_faults,omitempty"`
	PrefixedPass       int    `json:"prefixed_pass"`
	PrefixedTotal      int    `json:"prefixed_total"`
	PrefixedFaults     int    `json:"prefixed_faults,omitempty"`
	PrefixedCachedToks *int   `json:"prefixed_cached_tokens,omitempty"`
	PrefixedRegression bool   `json:"prefixed_regression"`
}

type prefixExperimentOptions struct {
	model         string
	prefixContent string
	prefixTokens  int
	ctxTokens     int
	familiesRaw   string
	repeats       int
	seed          uint64
	backend       string
	outPath       string
	planOnly      bool
	mode          string
}

func cmdExperimentPrefix(ctx context.Context, args []string) int {
	opts, code, ok := parsePrefixExperimentFlags(args)
	if !ok {
		return code
	}
	families, err := parsePrefixFamilies(opts.familiesRaw)
	if err != nil {
		errPrint("invalid tool families", err.Error(), "use tool_call,tool_args_exact,tool_result_injection")
		return exitUsage
	}
	prefixRaw, err := boundedio.ReadFile(opts.prefixContent, maxPrefixContentBytes)
	if err != nil {
		errPrint("could not read prefix content: "+err.Error(), "", "pass a readable local file to --prefix-content")
		return exitError
	}
	spec, err := eval.SealPrefixPair(prefixRaw, opts.prefixTokens, defaultPrefixTaskReserve, defaultPrefixOutReserve, opts.ctxTokens)
	if err != nil {
		errPrint("refused prefix condition before inference: "+err.Error(), "", "raise --ctx or shorten --prefix-tokens")
		return exitError
	}
	if err := experiment.VerifyToolComponentGraderSelfTest(); err != nil {
		errPrint("tool-component grader self-test failed: "+err.Error(), "", "")
		return exitError
	}
	if opts.planOnly {
		return finishPrefixReport(prefixExperimentReport{
			Schema: prefixExperimentSchema, Model: opts.model, Seed: opts.seed,
			Repeats: opts.repeats, Prefix: spec, PlanSealed: true, GraderSelfTestPassed: true,
			Note: "short and prefixed outcomes are sealed as separate paired cells and never pooled; prefix text is omitted",
		}, opts.outPath, opts.mode)
	}
	b, code := newBackend(ctx, opts.model, opts.backend, false)
	if code != exitOK {
		return code
	}
	report, err := runPairedPrefixExperiment(ctx, b, opts, spec, prefixRaw, families)
	if err != nil {
		errPrint("prefix experiment failed: "+err.Error(), "", "")
		return exitError
	}
	return finishPrefixReport(report, opts.outPath, opts.mode)
}

func parsePrefixExperimentFlags(args []string) (prefixExperimentOptions, int, bool) {
	fs := commandFlags("experiment prefix")
	prefixPath := fs.String("prefix-content", "", "local file supplying private prefix text (never written to records)")
	prefixTokens := fs.Int("prefix-tokens", 0, "declared token count of --prefix-content")
	ctxTokens := fs.Int("ctx", 8192, "enforced context size in tokens")
	familiesRaw := fs.String("families", "tool_call,tool_args_exact,tool_result_injection", "comma-separated tool families")
	repeats := fs.Int("k", 1, "paired repeats per family (1..20)")
	seed := fs.Uint64("seed", 7, "deterministic generator seed")
	backend := fs.String("backend", "", "serving backend")
	outPath := fs.String("out", "", "write JSON report to PATH (mode 0600)")
	planOnly := fs.Bool("plan-only", false, "seal prefix condition without running inference")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return prefixExperimentOptions{}, code, false
	}
	if !render.ValidMode(*mode) || fs.NArg() != 1 || strings.TrimSpace(*prefixPath) == "" || *repeats < 1 || *repeats > 20 {
		errPrint("invalid experiment prefix arguments", "",
			"fitr experiment prefix <model> --prefix-content PATH --prefix-tokens N [--ctx N]")
		return prefixExperimentOptions{}, exitUsage, false
	}
	return prefixExperimentOptions{
		model: fs.Arg(0), prefixContent: *prefixPath, prefixTokens: *prefixTokens,
		ctxTokens: *ctxTokens, familiesRaw: *familiesRaw, repeats: *repeats,
		seed: *seed, backend: *backend, outPath: *outPath, planOnly: *planOnly, mode: *mode,
	}, exitOK, true
}

func parsePrefixFamilies(raw string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !eval.FamilyKnown(name) {
			return nil, fmt.Errorf("unknown family %q", name)
		}
		probe := eval.Generate(eval.CheckSpec{
			ID: name, Kind: "check", Need: "tool_calling", Family: name, NumPredict: defaultPrefixOutReserve,
		}, 1)
		if !probe.UsesToolChannel() {
			return nil, fmt.Errorf("family %q is not a tool-channel family", name)
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, errors.New("at least one tool family is required")
	}
	return out, nil
}

func runPairedPrefixExperiment(
	ctx context.Context, b llm.Backend, opts prefixExperimentOptions,
	spec eval.PrefixPairSpec, prefixRaw []byte, families []string,
) (prefixExperimentReport, error) {
	enforcedCtx := spec.EnforcedContextTokens
	if obs, ok := b.(llm.EffectiveContextObserver); ok {
		if eff, observed, err := obs.EffectiveContext(ctx, opts.model); err == nil && observed && eff > 0 {
			if eff < enforcedCtx {
				enforcedCtx = eff
			}
		}
	}
	var err error
	spec, err = eval.SealPrefixPair(prefixRaw, opts.prefixTokens, defaultPrefixTaskReserve, defaultPrefixOutReserve, enforcedCtx)
	if err != nil {
		return prefixExperimentReport{}, fmt.Errorf("verified effective context cannot hold prefix: %w", err)
	}
	if err := experiment.VerifyToolComponentGraderSelfTest(); err != nil {
		return prefixExperimentReport{}, fmt.Errorf("tool-component grader self-test failed: %w", err)
	}
	report := prefixExperimentReport{
		Schema: prefixExperimentSchema, Model: opts.model, Backend: b.Name(),
		Seed: opts.seed, Repeats: opts.repeats, Prefix: spec, PlanSealed: true,
		GraderSelfTestPassed: true,
		Note:                 "short and prefixed outcomes are separate paired cells and never pooled; prefix text is omitted",
	}
	prefixText := string(prefixRaw)
	for _, fam := range families {
		cell := runPairedPrefixFamily(ctx, b, opts, fam, prefixText, enforcedCtx)
		if cell.PrefixedRegression {
			report.Regressed = append(report.Regressed, fam)
		}
		report.Families = append(report.Families, cell)
	}
	return report, nil
}

func runPairedPrefixFamily(
	ctx context.Context, b llm.Backend, opts prefixExperimentOptions,
	family, prefixText string, enforcedCtx int,
) pairedPrefixFamilyReport {
	cell := pairedPrefixFamilyReport{Family: family}
	sampling := ollama.Sampling{NumCtx: enforcedCtx, NumPredict: defaultPrefixOutReserve}
	for i := range opts.repeats {
		inst := eval.Generate(eval.CheckSpec{
			ID: family, Kind: "check", Need: "tool_calling", Family: family, NumPredict: defaultPrefixOutReserve,
		}, opts.seed+uint64(i))
		if !inst.UsesToolChannel() {
			continue
		}
		runOnePrefixCell(ctx, b, opts.model, inst, []ollama.Message{{Role: "user", Content: inst.Prompt}}, sampling, &cell.ShortPass, &cell.ShortTotal, &cell.ShortFaults, nil)
		prefixedMsgs := []ollama.Message{{Role: "user", Content: prefixText + "\n\n" + inst.Prompt}}
		runOnePrefixCell(ctx, b, opts.model, inst, prefixedMsgs, sampling, &cell.PrefixedPass, &cell.PrefixedTotal, &cell.PrefixedFaults, &cell.PrefixedCachedToks)
	}
	if cell.ShortTotal > 0 && cell.PrefixedTotal > 0 &&
		cell.ShortPass == cell.ShortTotal && cell.PrefixedPass < cell.PrefixedTotal {
		cell.PrefixedRegression = true
	}
	return cell
}

func runOnePrefixCell(
	ctx context.Context, b llm.Backend, model string, inst eval.Instance,
	msgs []ollama.Message, sampling ollama.Sampling,
	passCount, totalCount, faultCount *int, cachedOut **int,
) {
	msg, metrics, err := b.Chat(ctx, model, msgs, inst.Tools, sampling)
	if err != nil {
		*faultCount++
		return
	}
	if cachedOut != nil && metrics.CacheKnown {
		v := metrics.CachedTokens
		*cachedOut = &v
	}
	*totalCount++
	if passed, _ := inst.GradeCall(msg); passed {
		*passCount++
	}
}

func finishPrefixReport(report prefixExperimentReport, outPath, mode string) int {
	if outPath != "" {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			errPrint("could not marshal prefix report: "+err.Error(), "", "")
			return exitError
		}
		if err := atomicfile.Write(outPath, append(raw, '\n'), 0o600); err != nil {
			errPrint("could not write prefix report: "+err.Error(), "", "")
			return exitError
		}
	}
	switch render.Resolve(mode) {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint("could not encode prefix report: "+err.Error(), "", "")
			return exitError
		}
	default:
		writePrefixReportText(report)
	}
	return exitOK
}

func writePrefixReportText(report prefixExperimentReport) {
	fmt.Fprintf(os.Stdout, "PREFIX PAIR  %s\n", terminalText(report.Model))
	fmt.Fprintf(os.Stdout, "  prefix       %s (%d tokens, enforced ctx %d)\n",
		terminalText(report.Prefix.PrefixSHA256), report.Prefix.PrefixTokens, report.Prefix.EnforcedContextTokens)
	for _, cell := range report.Families {
		line := fmt.Sprintf("  %-24s short=%d/%d  prefixed=%d/%d",
			cell.Family, cell.ShortPass, cell.ShortTotal, cell.PrefixedPass, cell.PrefixedTotal)
		if cell.PrefixedCachedToks != nil {
			line += fmt.Sprintf("  cached=%d", *cell.PrefixedCachedToks)
		}
		if cell.PrefixedRegression {
			line += "  [REGRESSION behind prefix]"
		}
		fmt.Fprintln(os.Stdout, line)
	}
	if len(report.Regressed) > 0 {
		fmt.Fprintf(os.Stdout, "  regression   %s\n", strings.Join(report.Regressed, ", "))
	}
	for _, cs := range report.ComponentSummary {
		fmt.Fprintf(os.Stdout, "  components@%d  selection=%d/%d  exact_args=%d/%d  lookup=%d/%d  reflection=%d/%d\n",
			cs.DepthTokens, cs.SelectionPass, cs.SelectionTotal, cs.ExactArgsPass, cs.ExactArgsTotal,
			cs.LookupFaithfulnessPass, cs.LookupFaithfulnessTotal, cs.EvidenceReflectionPass, cs.EvidenceReflectionTotal)
	}
}
