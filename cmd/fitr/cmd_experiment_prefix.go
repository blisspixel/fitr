package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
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
	ComponentPolicy      string                                `json:"component_policy,omitempty"`
	ComponentGaps        []componentGap                        `json:"component_gaps,omitempty"`
	Sampling             ollama.Sampling                       `json:"sampling"`
	PlanSHA256           string                                `json:"plan_sha256,omitempty"`
	PlannedFamilies      []string                              `json:"planned_families,omitempty"`
	ContextVerified      bool                                  `json:"context_verified"`
	TokenSource          string                                `json:"prefix_token_source"`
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
	ShortRefusals      int    `json:"short_refusals,omitempty"`
	PrefixedRefusals   int    `json:"prefixed_refusals,omitempty"`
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
	components    bool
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
		errPrint("could not read prefix content", "", "pass a readable local file to --prefix-content")
		return exitError
	}
	spec, err := eval.SealPrefixPair(prefixRaw, opts.prefixTokens, defaultPrefixTaskReserve, defaultPrefixOutReserve, opts.ctxTokens)
	if err != nil {
		errPrint("refused prefix condition before inference: "+err.Error(), "", "raise --ctx or shorten --prefix-tokens")
		return exitError
	}
	if opts.planOnly {
		report, err := sealPrefixReport(opts, spec, families, opts.backend, "operator", false)
		if err != nil {
			errPrint("prefix plan failed", err.Error(), "")
			return exitError
		}
		return finishPrefixReport(report, opts.outPath, opts.mode)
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
	components := fs.Bool("components", false, "also check typed arguments, abstention, lookup and evidence reflection at both depths")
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
		seed: *seed, backend: *backend, outPath: *outPath, planOnly: *planOnly, components: *components, mode: *mode,
	}, exitOK, true
}

func parsePrefixFamilies(raw string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" || slices.Contains(out, name) {
			return nil, errors.New("empty or repeated tool family")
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
	declared, err := eval.SealPrefixPair(prefixRaw, opts.prefixTokens, defaultPrefixTaskReserve, defaultPrefixOutReserve, opts.ctxTokens)
	if err != nil || declared != spec {
		return prefixExperimentReport{}, errors.New("prefix condition differs from plan")
	}
	observer, ok := b.(llm.EffectiveContextObserver)
	if !ok {
		return prefixExperimentReport{}, errors.New("backend cannot verify effective context")
	}
	eff, observed, err := observer.EffectiveContext(ctx, opts.model)
	if err != nil || !observed || eff <= 0 {
		return prefixExperimentReport{}, errors.New("effective context unavailable before prefix measurement")
	}
	enforcedCtx := min(eff, spec.EnforcedContextTokens)
	spec, err = eval.SealPrefixPair(prefixRaw, opts.prefixTokens, defaultPrefixTaskReserve, defaultPrefixOutReserve, enforcedCtx)
	if err != nil {
		return prefixExperimentReport{}, fmt.Errorf("verified effective context cannot hold prefix: %w", err)
	}
	tokenSource := "operator"
	if tokenizer, ok := b.(interface {
		PrefixTokenCount(context.Context, string) (int, error)
	}); ok {
		n, err := tokenizer.PrefixTokenCount(ctx, string(prefixRaw))
		if err != nil {
			return prefixExperimentReport{}, errors.New("prefix tokenizer did not return a usable count")
		}
		if n != opts.prefixTokens {
			return prefixExperimentReport{}, fmt.Errorf("prefix tokenizer observed %d tokens, declared %d", n, opts.prefixTokens)
		}
		tokenSource = "server_tokenizer"
	}
	report, err := sealPrefixReport(opts, spec, families, b.Name(), tokenSource, true)
	if err != nil {
		return prefixExperimentReport{}, err
	}
	prefixText := string(prefixRaw)
	for _, fam := range families {
		cell := runPairedPrefixFamily(ctx, b, opts, fam, prefixText, enforcedCtx)
		if cell.PrefixedRegression {
			report.Regressed = append(report.Regressed, fam)
		}
		report.Families = append(report.Families, cell)
	}
	if opts.components {
		runPrefixComponents(ctx, b, &report, prefixText)
	}
	return report, nil
}

// The digest is computed over the ordered condition before any chat. A
// preview names its declarations and cannot stand in for live verification.
func sealPrefixReport(opts prefixExperimentOptions, spec eval.PrefixPairSpec, families []string, backend, source string, verified bool) (prefixExperimentReport, error) {
	if err := experiment.VerifyToolComponentGraderSelfTest(); err != nil {
		return prefixExperimentReport{}, fmt.Errorf("tool-component grader self-test failed: %w", err)
	}
	if err := eval.VerifyPrefixGraders(); err != nil {
		return prefixExperimentReport{}, err
	}
	report := prefixExperimentReport{
		Sampling: ollama.Deterministic(spec.OutputReserveTokens, spec.EnforcedContextTokens),
		Schema:   prefixExperimentSchema, Model: opts.model, Backend: backend, Seed: opts.seed, Repeats: opts.repeats,
		Prefix: spec, PlannedFamilies: slices.Clone(families), ContextVerified: verified, TokenSource: source,
		GraderSelfTestPassed: true, PlanSealed: true,
		Note: "Each repeat sends the short cell then the prefixed cell. Token counts exclude the chat template. No prefix text is retained.",
	}
	if opts.components {
		if spec.EnforcedContextTokens-spec.PrefixTokens < spec.TaskTokens+2*spec.OutputReserveTokens {
			return prefixExperimentReport{}, errors.New("component cases require room for two turns and the task reserve")
		}
		report.ComponentPolicy = prefixComponentsV1
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return prefixExperimentReport{}, err
	}
	report.PlanSHA256 = fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	return report, nil
}

func runPairedPrefixFamily(
	ctx context.Context, b llm.Backend, opts prefixExperimentOptions,
	family, prefixText string, enforcedCtx int,
) pairedPrefixFamilyReport {
	cell := pairedPrefixFamilyReport{Family: family}
	sampling := ollama.Deterministic(defaultPrefixOutReserve, enforcedCtx)
	for i := range opts.repeats {
		inst := eval.Generate(eval.CheckSpec{
			ID: family, Kind: "check", Need: "tool_calling", Family: family, NumPredict: defaultPrefixOutReserve,
		}, opts.seed+uint64(i))
		if !inst.UsesToolChannel() {
			continue
		}
		runOnePrefixCell(ctx, b, opts.model, inst, inst.Prompt, sampling, &cell.ShortPass, &cell.ShortTotal, &cell.ShortFaults, &cell.ShortRefusals, nil)
		var cached *int
		runOnePrefixCell(ctx, b, opts.model, inst, prefixText+"\n\n"+inst.Prompt, sampling, &cell.PrefixedPass, &cell.PrefixedTotal, &cell.PrefixedFaults, &cell.PrefixedRefusals, &cached)
		if opts.repeats == 1 {
			cell.PrefixedCachedToks = cached
		}
	}
	cell.PrefixedRegression = cell.ShortTotal == opts.repeats && cell.PrefixedTotal == opts.repeats &&
		cell.ShortPass == cell.ShortTotal && cell.PrefixedPass < cell.PrefixedTotal
	return cell
}

func runOnePrefixCell(ctx context.Context, b llm.Backend, model string, inst eval.Instance,
	prompt string, sampling ollama.Sampling, passCount, totalCount, faultCount, refusals *int, cachedOut **int) {
	msg, metrics, err := b.Chat(ctx, model, []ollama.Message{{Role: "user", Content: prompt}}, inst.Tools, sampling)
	if gap := prefixGap(metrics, sampling, err); gap != "" {
		if gap == "refused" {
			*refusals++
		} else {
			*faultCount++
		}
		return
	}
	if cachedOut != nil && metrics.CacheKnown && metrics.CachedTokens >= 0 {
		*cachedOut = new(metrics.CachedTokens)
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
	fmt.Fprintf(os.Stdout, "  prefix       %s (%d tokens, context limit %d)\n",
		terminalText(report.Prefix.PrefixSHA256), report.Prefix.PrefixTokens, report.Prefix.EnforcedContextTokens)
	if report.PlanSHA256 != "" {
		fmt.Fprintf(os.Stdout, "  plan         %s (%s, context verified=%t)\n", report.PlanSHA256, report.TokenSource, report.ContextVerified)
	}
	for _, cell := range report.Families {
		line := fmt.Sprintf("  %-24s short=%d/%d  prefixed=%d/%d",
			cell.Family, cell.ShortPass, cell.ShortTotal, cell.PrefixedPass, cell.PrefixedTotal)
		if cell.ShortFaults+cell.PrefixedFaults+cell.ShortRefusals+cell.PrefixedRefusals > 0 {
			line += fmt.Sprintf("  short/prefixed faults=%d/%d refusals=%d/%d", cell.ShortFaults, cell.PrefixedFaults, cell.ShortRefusals, cell.PrefixedRefusals)
		}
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
	for _, gap := range report.ComponentGaps {
		fmt.Fprintf(os.Stdout, "  gap@%d  %s repeat %d %s %s\n", gap.Depth, gap.Case, gap.Repeat, gap.Turn, gap.Disposition)
	}
	for _, cs := range report.ComponentSummary {
		fmt.Fprintf(os.Stdout, "  components@%d  selection=%d/%d  exact_args=%d/%d  lookup=%d/%d  reflection=%d/%d\n",
			cs.DepthTokens, cs.SelectionPass, cs.SelectionTotal, cs.ExactArgsPass, cs.ExactArgsTotal,
			cs.LookupFaithfulnessPass, cs.LookupFaithfulnessTotal, cs.EvidenceReflectionPass, cs.EvidenceReflectionTotal)
	}
}
