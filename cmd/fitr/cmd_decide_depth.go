package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/strictjson"
)

// Depth decisions stand alone. A filename and local SHA-256 cannot join
// these observations to a separately measured battery or a fresh role.
func decideDepth(path string, spec decision.DecisionSpec, mode string) int {
	raw, err := boundedio.ReadFile(path, 1<<20)
	if err != nil || strictjson.Validate(raw) != nil {
		return invalidDepth()
	}
	var receipt depthResult
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&receipt) != nil {
		return invalidDepth()
	}
	completion := receipt.Completion
	receipt.Completion = ""
	digest, err := autoDigest(receipt)
	if err != nil || digest != completion || !receipt.ValidLiveMeasurements() {
		return invalidDepth()
	}
	evidence := receipt.DecisionEvidence()
	result, err := decision.EvaluateDepthOnly(spec, evidence)
	if err != nil {
		errPrint("invalid depth decision", err.Error(), "use a decision containing only cold_prefill_seconds_at requirements")
		return exitUsage
	}
	result.PlanSHA256 = receipt.Plan.PlanSHA256
	result.CompletionSHA256 = completion
	switch mode {
	case "json":
		if writeExperimentJSON(result) != exitOK {
			return exitError
		}
	case "none":
	default:
		fmt.Fprintf(os.Stdout, "Cold prefill   %s   %s\n", result.State, result.PlanSHA256)
		for _, r := range result.Requirements {
			fmt.Fprintf(os.Stdout, "  %s   %s   %s\n", terminalText(r.ID), r.State, terminalText(r.Reason))
		}
	}
	return decisionExitCode(result.State)
}

func invalidDepth() int {
	errPrint("missing, changed or invalid live depth report", "", "use a complete report written by fitr experiment depth --live --out")
	return exitError
}
