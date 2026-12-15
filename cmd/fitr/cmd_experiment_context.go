package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/contextquality"
	"github.com/blisspixel/fitr/internal/render"
)

const experimentContextConditionHelp = `usage:
  fitr experiment context --target-tokens N --artifact SHA256 --quant Q --template-digest SHA256 --runtime-build B --endpoint-identity SHA256 --device-key SHA256 --kv K --plan-out plan.json [--family F] [--position beginning|middle|end] [--seed N] [--generation-reserve N] [--reasoning-reserve N] [--window-tokens N] [--accounting-source native|unknown|byte-pack] [--retrieval-policy SHA256] [--display MODE]
  fitr experiment context --evaluate bundle.json [--display MODE]

Seals a matched-length fitr.context-token-account.v2 plan (payload vs overhead
vs reserve across focused, unrelated_filler, topical_distractor, stale_corrected,
and answer_absent conditions at a declared beginning/middle/end position) to a
mode 0600 file, or reads back and evaluates a recorded bundle without contacting
a runtime. Mismatched lengths, missing accounting, and collapsed denominators
are refused.`

func isTokenConditionContextArgs(args []string) bool {
	if len(args) > 0 && (args[0] == "condition" || args[0] == "token") {
		return true
	}
	for _, arg := range args {
		if arg == "--plan-out" || strings.HasPrefix(arg, "--plan-out=") ||
			arg == "--evaluate" || strings.HasPrefix(arg, "--evaluate=") ||
			arg == "--target-tokens" || strings.HasPrefix(arg, "--target-tokens=") {
			return true
		}
	}
	return false
}

type tokenConditionCLIOpts struct {
	targetRaw, familyRaw, positionRaw          string
	seed                                       uint64
	genReserve, reasonReserve, windowTokens    int
	artifact, quant, templateDigest            string
	accountingSource, runtimeBuild, endpointID string
	deviceKey, kvDtype, retrievalPolicy        string
	planOut, evaluatePath, mode                string
}

func parseTokenConditionCLIOpts(args []string) (tokenConditionCLIOpts, int, bool) {
	if len(args) > 0 && (args[0] == "condition" || args[0] == "token") {
		args = args[1:]
	}
	fs := commandFlags("experiment context")
	fs.Usage = func() { writeAskedHelp(os.Stdout, experimentContextConditionHelp) }
	var o tokenConditionCLIOpts
	fs.StringVar(&o.targetRaw, "target-tokens", "", "exact decimal integer usable-input token target (e.g. 64000; no K or byte suffix)")
	fs.StringVar(&o.familyRaw, "family", string(contextquality.IndirectRetrieval), "indirect_retrieval|distant_dependency|instruction_retention")
	fs.StringVar(&o.positionRaw, "position", string(contextquality.Middle), "beginning|middle|end")
	fs.Uint64Var(&o.seed, "seed", 7, "deterministic case seed")
	fs.IntVar(&o.genReserve, "generation-reserve", 128, "declared generation reserve tokens")
	fs.IntVar(&o.reasonReserve, "reasoning-reserve", 0, "declared reasoning reserve tokens")
	fs.IntVar(&o.windowTokens, "window-tokens", 0, "optional requested total window tokens (must exceed target + reserve)")
	fs.StringVar(&o.artifact, "artifact", "", "lowercase sha256 artifact digest")
	fs.StringVar(&o.quant, "quant", "", "weight quant label (e.g. Q4_K_M)")
	fs.StringVar(&o.templateDigest, "template-digest", "", "lowercase sha256 template/tokenizer digest")
	fs.StringVar(&o.accountingSource, "accounting-source", contextquality.AccountingNative, "native|unknown|byte-pack")
	fs.StringVar(&o.runtimeBuild, "runtime-build", "", "runtime build identifier")
	fs.StringVar(&o.endpointID, "endpoint-identity", "", "lowercase sha256 endpoint identity digest")
	fs.StringVar(&o.deviceKey, "device-key", "", "lowercase sha256 device fingerprint digest")
	fs.StringVar(&o.kvDtype, "kv", "", "observed KV cache dtype (e.g. f16, q8_0)")
	fs.StringVar(&o.retrievalPolicy, "retrieval-policy", "", "optional lowercase sha256 retrieval policy digest")
	fs.StringVar(&o.planOut, "plan-out", "", "path to write sealed fitr.context-token-account.v2 plan JSON (mode 0600)")
	fs.StringVar(&o.evaluatePath, "evaluate", "", "path to recorded fitr.context-token-account.bundle.v2 JSON to evaluate")
	fs.StringVar(&o.mode, "display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return o, code, false
	}
	if !render.ValidMode(o.mode) || fs.NArg() != 0 {
		errPrint("invalid token-condition context arguments", "", "fitr experiment context condition --help")
		return o, exitUsage, false
	}
	return o, exitOK, true
}

func cmdExperimentContextCondition(args []string) int {
	opts, code, ok := parseTokenConditionCLIOpts(args)
	if !ok {
		return code
	}
	evalTrimmed := strings.TrimSpace(opts.evaluatePath)
	planOutTrimmed := strings.TrimSpace(opts.planOut)
	if evalTrimmed != "" && (planOutTrimmed != "" || strings.TrimSpace(opts.targetRaw) != "") {
		errPrint("cannot combine --evaluate with plan-sealing flags", "", "pass either --evaluate PATH or --plan-out PATH")
		return exitUsage
	}
	if evalTrimmed != "" {
		return evaluateTokenConditionBundleCLI(evalTrimmed, render.Resolve(opts.mode))
	}
	return sealTokenConditionPlanCLI(opts, planOutTrimmed)
}

func sealTokenConditionPlanCLI(opts tokenConditionCLIOpts, planOutTrimmed string) int {
	if strings.TrimSpace(opts.targetRaw) == "" || planOutTrimmed == "" {
		errPrint("sealing a token-condition plan requires --target-tokens and --plan-out", "", "fitr experiment context condition --help")
		return exitUsage
	}
	target, err := contextquality.ParseUsableInputTarget(strings.TrimSpace(opts.targetRaw))
	if err != nil {
		errPrint("invalid --target-tokens", err.Error(), "pass a decimal integer such as 64000 without K or byte suffixes")
		return exitUsage
	}
	draft := contextquality.TokenConditionPlan{
		TargetUsableInputTokens: target,
		Semantics:               contextquality.SemanticsUsableInput,
		GenerationReserveTokens: opts.genReserve,
		ReasoningReserveTokens:  opts.reasonReserve,
		RequestedWindowTokens:   opts.windowTokens,
		RetrievalPolicySHA256:   strings.TrimSpace(opts.retrievalPolicy),
		Identity: contextquality.TokenIdentity{
			ArtifactDigest:    strings.TrimSpace(opts.artifact),
			WeightQuant:       strings.TrimSpace(opts.quant),
			TemplateDigest:    strings.TrimSpace(opts.templateDigest),
			AccountingSource:  strings.TrimSpace(opts.accountingSource),
			RuntimeBuild:      strings.TrimSpace(opts.runtimeBuild),
			EndpointIdentity:  strings.TrimSpace(opts.endpointID),
			DeviceFingerprint: strings.TrimSpace(opts.deviceKey),
			KVDtype:           strings.TrimSpace(opts.kvDtype),
		},
	}
	plan, err := contextquality.NewMatchedConditionPlan(
		draft,
		contextquality.Family(strings.TrimSpace(opts.familyRaw)),
		contextquality.Position(strings.TrimSpace(opts.positionRaw)),
		opts.seed,
	)
	if err != nil {
		errPrint("could not seal token-condition plan", err.Error(), "fitr experiment context condition --help")
		return exitUsage
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil || atomicfile.Write(planOutTrimmed, append(raw, '\n'), 0o600) != nil {
		errPrint("could not write token-condition plan", planOutTrimmed, "")
		return exitError
	}
	return writeTokenConditionPlan(plan, planOutTrimmed, render.Resolve(opts.mode))
}

func evaluateTokenConditionBundleCLI(path, mode string) int {
	raw, err := boundedio.ReadFile(path, contextquality.MaxConditionBundleBytes)
	if err != nil {
		errPrint("could not read token-condition bundle", err.Error(), "")
		return exitError
	}
	_, report, err := contextquality.DecodeAndEvaluateConditionBundle(raw)
	if err != nil {
		errPrint("could not evaluate token-condition bundle", err.Error(), "check sealed plan digests, matched lengths, and full cell denominator")
		return exitError
	}
	if code := writeTokenConditionReport(report, mode); code != exitOK {
		return code
	}
	return tokenConditionExitCode(report.State)
}

func tokenConditionExitCode(state string) int {
	switch state {
	case contextquality.TokenQualified:
		return exitOK
	case contextquality.TokenQualityFailed:
		return exitGates
	default:
		return exitUnresolved
	}
}

func writeTokenConditionPlan(plan contextquality.TokenConditionPlan, outPath, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Token-accounted matched-condition plan (sealed; no runtime requests)")
		fmt.Fprintf(os.Stdout, "  schema       %s\n", plan.Schema)
		fmt.Fprintf(os.Stdout, "  target       %d usable-input tokens\n", plan.TargetUsableInputTokens)
		if plan.RequestedWindowTokens > 0 {
			fmt.Fprintf(os.Stdout, "  window       %d tokens (generation reserve %d, reasoning reserve %d)\n",
				plan.RequestedWindowTokens, plan.GenerationReserveTokens, plan.ReasoningReserveTokens)
		} else if plan.GenerationReserveTokens > 0 || plan.ReasoningReserveTokens > 0 {
			fmt.Fprintf(os.Stdout, "  reserve      generation %d, reasoning %d tokens\n",
				plan.GenerationReserveTokens, plan.ReasoningReserveTokens)
		}
		if len(plan.Cases) > 0 {
			fmt.Fprintf(os.Stdout, "  work         family=%s position=%s seed=%d cells=%d\n",
				plan.Cases[0].Family, plan.Cases[0].Position, plan.Cases[0].Seed, len(plan.Cases))
		}
		fmt.Fprintf(os.Stdout, "  plan_sha256  %s\n", plan.PlanSHA256)
		fmt.Fprintf(os.Stdout, "  file         %s\n", terminalText(outPath))
		return exitOK
	}
}

func writeTokenConditionReport(report contextquality.ConditionReport, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(report)
	default:
		fmt.Fprintf(os.Stdout, "%s  %s\n", report.Schema, strings.ToUpper(report.State))
		fmt.Fprintf(os.Stdout, "  target       %s (%s)\n", report.TargetLabel, report.Semantics)
		fmt.Fprintf(os.Stdout, "  plan_sha256  %s\n", report.PlanSHA256)
		fmt.Fprintf(os.Stdout, "  counts       passed=%d failed=%d unresolved=%d total=%d\n",
			report.Passed, report.Failed, report.Unresolved, len(report.Cases))
		for _, c := range report.Cases {
			fmt.Fprintf(os.Stdout, "  cell         #%d %-18s %-10s %s\n", c.Sequence, c.Condition, c.Position, c.Outcome)
		}
		fmt.Fprintf(os.Stdout, "  uncertainty  %s\n", report.Uncertainty)
		fmt.Fprintf(os.Stdout, "  reason       %s\n", report.Reason)
		fmt.Fprintf(os.Stdout, "  next         %s\n", report.NextAction)
		return exitOK
	}
}
