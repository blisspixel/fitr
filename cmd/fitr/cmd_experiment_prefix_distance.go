package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
)

const maxPrefixDistanceBundleBytes = 8 << 20

const prefixDistanceUsage = `usage:
  fitr experiment prefix-distance plan --host ID --config-a ID --config-b ID --prefix-tokens N --opt-in-synthetic [--input-budget N] [--output-budget N] [--distances 0,1,4,16] [--blocks N] [--seed S] [--out PATH] [--display MODE]
  fitr experiment prefix-distance <bundle.json> [--display auto|rich|plain|json|none]

Offline prefix-reuse distance planner and evaluator (Issue #264).
Makes zero network or model calls, preserves raw uncached prefill evidence,
and never mutates serving configurations or rankings.
`

func cmdExperimentPrefixDistance(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, prefixDistanceUsage)
		return exitUsage
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		writeAskedHelp(os.Stdout, prefixDistanceUsage)
		return exitOK
	}
	if args[0] == "plan" {
		return cmdExperimentPrefixDistancePlan(args[1:])
	}
	return cmdExperimentPrefixDistanceEval(args)
}

func cmdExperimentPrefixDistancePlan(args []string) int {
	fs := commandFlags("experiment prefix-distance plan")
	hostID := fs.String("host", "", "same-host identifier")
	cfgA := fs.String("config-a", "", "first already-qualified configuration ID")
	cfgB := fs.String("config-b", "", "second already-qualified configuration ID")
	prefixTokens := fs.Int("prefix-tokens", 2048, "fixed equal-length prefix token count")
	inputBudget := fs.Int("input-budget", 4096, "fixed input token budget")
	outputBudget := fs.Int("output-budget", 256, "fixed output token budget")
	distsRaw := fs.String("distances", "0,1,4,16", "comma-separated ascending reuse distances")
	blocks := fs.Int("blocks", 2, "number of randomized paired blocks per split")
	seed := fs.Uint64("seed", 7, "deterministic generator seed")
	optIn := fs.Bool("opt-in-synthetic", false, "explicit opt-in for synthetic text probes")
	outPath := fs.String("out", "", "write sealed JSON plan to PATH (mode 0600)")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 || !render.ValidMode(*mode) {
		errPrint("invalid prefix-distance plan arguments", "", "fitr experiment prefix-distance --help")
		return exitUsage
	}
	dists, err := parseDistanceList(*distsRaw)
	if err != nil {
		errPrint("invalid --distances", err.Error(), "use ascending integers like 0,1,4,16")
		return exitUsage
	}
	plan, err := experiment.PlanPrefixDistance(experiment.PrefixDistancePlanSpec{
		HostID:             *hostID,
		OptInSyntheticText: *optIn,
		PrefixTokens:       *prefixTokens,
		InputBudgetTokens:  *inputBudget,
		OutputBudgetTokens: *outputBudget,
		Distances:          dists,
		PairedBlocks:       *blocks,
		Seed:               *seed,
		Configs: []experiment.PrefixDistanceConfig{
			{ConfigID: *cfgA, Qualified: true, UncachedEvidencePreserved: true},
			{ConfigID: *cfgB, Qualified: true, UncachedEvidencePreserved: true},
		},
	})
	if err != nil {
		errPrint("prefix-distance plan failed", err.Error(), "pass --host, --config-a, --config-b, and --opt-in-synthetic")
		return exitUsage
	}
	if *outPath != "" {
		raw, err := json.MarshalIndent(plan, "", "  ")
		if err != nil {
			errPrint("could not encode plan", err.Error(), "")
			return exitError
		}
		if err := atomicfile.Write(*outPath, append(raw, '\n'), 0o600); err != nil {
			errPrint("could not write plan", err.Error(), "")
			return exitError
		}
	}
	return emitPrefixDistancePlan(plan, *mode)
}

func cmdExperimentPrefixDistanceEval(args []string) int {
	fs := commandFlags("experiment prefix-distance")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 || !render.ValidMode(*mode) {
		errPrint("expected one prefix-distance bundle JSON file", "",
			"fitr experiment prefix-distance <bundle.json> [--display auto|rich|plain|json|none]")
		return exitUsage
	}
	raw, err := boundedio.ReadFile(fs.Arg(0), maxPrefixDistanceBundleBytes)
	if err != nil {
		errPrint("could not read prefix-distance bundle", err.Error(), "pass a readable regular JSON file")
		return exitError
	}
	bundle, err := experiment.LoadPrefixDistanceBundle(raw)
	if err != nil {
		errPrint("invalid prefix-distance bundle", err.Error(), "use schema "+experiment.PrefixDistanceBundleSchema)
		return exitError
	}
	report, err := experiment.EvaluatePrefixDistance(bundle)
	if err != nil {
		errPrint("prefix-distance evaluation failed", err.Error(), "fix bundle provenance, budgets, or duplicate sample IDs")
		return exitError
	}
	return emitPrefixDistanceReport(report, *mode)
}

func parseDistanceList(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			return nil, fmt.Errorf("empty distance entry in %q", raw)
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return nil, fmt.Errorf("non-integer distance %q", s)
		}
		out = append(out, v)
	}
	return out, nil
}

func emitPrefixDistancePlan(plan experiment.PrefixDistancePlan, mode string) int {
	switch mode {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(plan); err != nil {
			errPrint("could not encode plan", err.Error(), "")
			return exitError
		}
	default:
		fmt.Printf("prefix-reuse distance plan (%s)\n", terminalText(plan.HostID))
		fmt.Printf("  configs    %s vs %s\n", terminalText(plan.Configs[0].ConfigID), terminalText(plan.Configs[1].ConfigID))
		fmt.Printf("  distances  %v (%d paired blocks x 2 splits = %d sequences)\n",
			plan.Distances, plan.PairedBlocks, len(plan.Sequences))
		fmt.Printf("  budgets    prefix=%d input=%d output=%d (opt-in synthetic)\n",
			plan.PrefixTokens, plan.InputBudgetTokens, plan.OutputBudgetTokens)
		fmt.Printf("  plan_sha   %s\n", terminalText(plan.PlanSHA256))
	}
	return exitOK
}

func emitPrefixDistanceReport(report experiment.PrefixDistanceReport, mode string) int {
	switch mode {
	case "none":
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			errPrint("could not encode report", err.Error(), "")
			return exitError
		}
	default:
		fmt.Print(renderPrefixDistanceText(report))
	}
	if report.Status != "observed" {
		return exitUnresolved
	}
	return exitOK
}

func renderPrefixDistanceText(report experiment.PrefixDistanceReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "prefix-reuse distance (%s)\n", terminalText(report.Status))
	fmt.Fprintf(&b, "  host           %s\n", terminalText(report.HostID))
	if report.StopReason != "" {
		fmt.Fprintf(&b, "  stop_reason    %s\n", terminalText(report.StopReason))
	}
	fmt.Fprintf(&b, "  warmup_check   distinguishable=%t  held_out_consistent=%t\n",
		report.WarmupDistinguishable, report.HeldOutConsistent)
	fmt.Fprintf(&b, "  unknown_counts reused_tokens=%d  memory_pressure=%d\n",
		report.UnknownReusedCounterCount, report.UnknownMemoryPressureCount)
	fmt.Fprintf(&b, "  primary        adjacent=%s  large=%s  reversal=%t\n",
		terminalText(report.Primary.AdjacentWinner), terminalText(report.Primary.LargeDistanceWinner),
		report.Primary.ReversalDetected)
	if report.Primary.CrossoverDistance != nil {
		fmt.Fprintf(&b, "  crossover      distance=%d\n", *report.Primary.CrossoverDistance)
	}
	for _, d := range report.Primary.Distances {
		fmt.Fprintf(&b, "  d=%-3d (%5d tok) winner=%-12s (%s)\n",
			d.Distance, d.InterveningTokens, terminalText(d.Winner), terminalText(d.Reason))
	}
	if report.ScreenVsDense != nil {
		s := report.ScreenVsDense
		fmt.Fprintf(&b, "  screen_vs_dense time_ratio=%.3f (<=0.10: %t) matched=%d wrong_confident=%d abstentions=%d\n",
			s.ProbeTimeRatio, s.MeetsOneTenthProbeTimeTarget, s.MatchedConfident, s.WrongConfidentChoices, s.Abstentions)
	}
	b.WriteString("  scope          workload observation only; raw uncached evidence preserved; no automatic config changes\n")
	return b.String()
}
