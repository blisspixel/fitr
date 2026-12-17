package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/render"
)

func cmdDecide(_ context.Context, args []string) int {
	fs := commandFlags("decide")
	depthPath := fs.String("depth-report", "", "evaluate a completed live depth report against cold-prefill requirements")
	specPath := fs.String("spec", "", "decision specification JSON")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	allowPaged := fs.Bool("allow-paged", false, "opt in to allowing paged-weight configurations in capacity requirements")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if !render.ValidMode(*mode) {
		errPrint("invalid display mode", *mode, "use auto, rich, plain, json, or none")
		return exitUsage
	}
	if strings.TrimSpace(*specPath) == "" {
		errPrint("missing decision specification", "--spec is required",
			"fitr decide [model|result.json] --spec decision.json")
		return exitUsage
	}
	if fs.NArg() > 1 {
		errPrint("too many arguments", "decide accepts one model or result path",
			"fitr decide [model|result.json] --spec decision.json")
		return exitUsage
	}

	spec, err := decision.LoadSpec(*specPath)
	if err != nil {
		errPrint("could not load decision specification: "+err.Error(), "", "fix the spec and run fitr decide again")
		return exitError
	}
	if *depthPath != "" {
		if fs.NArg() != 0 || *allowPaged {
			return exitUsage
		}
		return decideDepth(*depthPath, spec, render.Resolve(*mode))
	}
	if *allowPaged {
		for i := range spec.Requirements {
			if spec.Requirements[i].Capacity != nil {
				spec.Requirements[i].Capacity.AllowPaged = true
			}
		}
	}
	selected, code, ok := selectViewResult(fs.Arg(0), fs.NArg() == 1)
	if !ok {
		return code
	}
	evaluation, err := decision.Evaluate(selected, spec)
	if err != nil {
		errPrint("could not evaluate decision: "+err.Error(), "", "inspect the sealed result with fitr view --full")
		return exitError
	}
	return renderEvaluation(evaluation, render.Resolve(*mode))
}

func renderEvaluation(evaluation decision.Evaluation, mode string) int {
	if mode != "none" {
		if mode == "json" {
			if err := writeDecisionJSON(evaluation); err != nil {
				errPrint("could not render decision: "+err.Error(), "", "")
				return exitError
			}
		} else {
			writeDecisionText(evaluation)
		}
	}
	return decisionExitCode(evaluation.State)
}

func writeDecisionJSON(evaluation decision.Evaluation) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(evaluation)
}

func writeDecisionText(evaluation decision.Evaluation) {
	fmt.Fprintf(os.Stdout, "DECISION  %s\n", strings.ToUpper(string(evaluation.State)))
	fmt.Fprintf(os.Stdout, "  %-10s %s\n", "spec", terminalText(evaluation.SpecName))
	fmt.Fprintf(os.Stdout, "  %-10s %s\n", "evidence", terminalText(string(evaluation.Evidence)))
	fmt.Fprintf(os.Stdout, "  %-10s %s\n", "subject", terminalText(evaluation.Subject.ResolvedModel))
	fmt.Fprintf(os.Stdout, "  %-10s %s\n", "config", terminalText(evaluation.Subject.ID))
	if digest := analysis.ShortDigest(evaluation.Subject.ArtifactDigest); digest != "" {
		fmt.Fprintf(os.Stdout, "  %-10s sha256:%s", "artifact", digest)
		if evaluation.Subject.Quant != "" {
			fmt.Fprintf(os.Stdout, "  quant %s is a recipe label", terminalText(evaluation.Subject.Quant))
		}
		fmt.Fprintln(os.Stdout)
	}
	if why := decisionWhyNot(evaluation); why != "" {
		fmt.Fprintf(os.Stdout, "  %-10s %s\n", "why not", why)
	}
	fmt.Fprintln(os.Stdout, "\nREQUIREMENTS")
	for _, requirement := range evaluation.Requirements {
		fmt.Fprintf(os.Stdout, "  %-12s %-22s %s\n",
			strings.ToUpper(string(requirement.State)), terminalText(requirement.ID), terminalText(requirement.Reason))
		if observed := decisionObservation(requirement); observed != "" {
			fmt.Fprintf(os.Stdout, "  %-12s %-22s %s\n", "", "observed", observed)
		}
		if len(requirement.Missing) > 0 {
			fmt.Fprintf(os.Stdout, "  %-12s %-22s %s\n", "", "missing",
				terminalText(strings.Join(requirement.Missing, "; ")))
		}
	}
	writeDecisionReasoning(evaluation)
	if evaluation.Objective != nil {
		fmt.Fprintln(os.Stdout, "\nOBJECTIVE")
		fmt.Fprintf(os.Stdout, "  %-12s %-22s %s\n", strings.ToUpper(string(evaluation.Objective.State)),
			terminalText(evaluation.Objective.Metric), terminalText(evaluation.Objective.Reason))
	}
	if evaluation.NextAction != nil {
		fmt.Fprintln(os.Stdout, "\nNEXT")
		switch {
		case len(evaluation.NextAction.Argv) > 0:
			argv := make([]string, 0, len(evaluation.NextAction.Argv))
			for _, argument := range evaluation.NextAction.Argv {
				argv = append(argv, terminalText(argument))
			}
			fmt.Fprintln(os.Stdout, "  "+strings.Join(argv, " "))
		case evaluation.NextAction.Experiment != "":
			fmt.Fprintln(os.Stdout, "  experiment "+terminalText(evaluation.NextAction.Experiment))
		case evaluation.NextAction.Code != "":
			// A code with no argv is not a command. Printing it as
			// "experiment" would invent a run that fitr does not have.
			fmt.Fprintln(os.Stdout, "  "+terminalText(evaluation.NextAction.Code))
		}
		fmt.Fprintln(os.Stdout, "  "+terminalText(evaluation.NextAction.Reason))
	}
}

func writeDecisionReasoning(evaluation decision.Evaluation) {
	account := evaluation.Reasoning
	if account == nil {
		return
	}
	requested := account.Requested
	if requested == "" {
		requested = "omitted"
	}
	fmt.Fprintln(os.Stdout, "\nREASONING")
	fmt.Fprintf(os.Stdout, "  %-12s %s\n", "requested", terminalText(requested))
	fmt.Fprintf(os.Stdout, "  %-12s %s\n", "application", terminalText(account.Application))
	if account.Comparison != "" {
		fmt.Fprintf(os.Stdout, "  %-12s %s\n", "comparison", terminalText(account.Comparison))
	}
	if account.MissingAction != "" {
		fmt.Fprintf(os.Stdout, "  %-12s %s\n", "action", terminalText(account.MissingAction))
	}
	if account.Note != "" {
		fmt.Fprintf(os.Stdout, "  %-12s %s\n", "note", terminalText(account.Note))
	}
}

func decisionWhyNot(evaluation decision.Evaluation) string {
	switch evaluation.State {
	case decision.DecisionEligible:
		return ""
	case decision.DecisionIneligible:
		for _, requirement := range evaluation.Requirements {
			if requirement.State == decision.RequirementDisproven {
				return terminalText(requirement.ID + " disproven: " + requirement.Reason)
			}
		}
	default:
		for _, requirement := range evaluation.Requirements {
			if requirement.State == decision.RequirementBlocked || requirement.State == decision.RequirementUnresolved {
				return terminalText(requirement.ID + " " + string(requirement.State) + ": " + requirement.Reason)
			}
		}
	}
	return ""
}

func decisionObservation(requirement decision.RequirementResult) string {
	if requirement.Observed == nil {
		return ""
	}
	value := fmt.Sprintf("%.4g %s", *requirement.Observed, requirement.Unit)
	if requirement.IntervalLow != nil && requirement.IntervalHigh != nil {
		value += fmt.Sprintf("; 95%% interval [%.4g, %.4g]", *requirement.IntervalLow, *requirement.IntervalHigh)
	}
	if requirement.IndependentUnits > 0 {
		value += fmt.Sprintf("; %d independent families", requirement.IndependentUnits)
	}
	return terminalText(value)
}

func decisionExitCode(state decision.EvaluationState) int {
	switch state {
	case decision.DecisionEligible:
		return exitOK
	case decision.DecisionIneligible:
		return exitGates
	default:
		return exitUnresolved
	}
}
