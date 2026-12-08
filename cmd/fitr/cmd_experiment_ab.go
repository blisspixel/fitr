package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
)

func cmdExperimentAB(args []string) int {
	fs := commandFlags("experiment ab")
	labelA := fs.String("a", "build-a", "label for endpoint A")
	labelB := fs.String("b", "build-b", "label for endpoint B")
	digestA := fs.String("digest-a", "", "content-addressed artifact digest on endpoint A")
	digestB := fs.String("digest-b", "", "content-addressed artifact digest on endpoint B")
	depthsRaw := fs.String("depths", "0,32768", "comma-separated prompt token depths")
	rounds := fs.Int("rounds", 4, "even number of counterbalanced rounds (2..20)")
	seed := fs.Uint64("seed", 7, "deterministic counterbalancing seed")
	planOut := fs.String("plan-out", "", "optional path to write sealed A/B plan JSON (mode 0600)")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 || !render.ValidMode(*mode) {
		errPrint("invalid A/B arguments", "", "fitr experiment ab --a build-a --b build-b --digest-a sha256:... --digest-b sha256:... --depths 0,32768 --rounds 4")
		return exitUsage
	}
	depths, err := parsePositiveIntList(*depthsRaw)
	if err != nil {
		errPrint("invalid --depths", err.Error(), "pass comma-separated non-negative token depths")
		return exitUsage
	}
	plan, err := experiment.NewABPlan(
		experiment.ABEndpointIdentity{Label: *labelA, ArtifactDigest: *digestA},
		experiment.ABEndpointIdentity{Label: *labelB, ArtifactDigest: *digestB},
		depths, *rounds, *seed,
	)
	if err != nil {
		errPrint("invalid A/B plan", err.Error(), "")
		return exitUsage
	}
	if out := strings.TrimSpace(*planOut); out != "" {
		raw, err := json.MarshalIndent(plan, "", "  ")
		if err != nil || atomicfile.Write(out, append(raw, '\n'), 0o600) != nil {
			errPrint("could not write A/B plan", out, "")
			return exitError
		}
	}
	return writeABPlan(plan, render.Resolve(*mode))
}

func writeABPlan(plan experiment.ABPlan, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Counterbalanced A/B plan (sealed; no network requests)")
		fmt.Fprintf(os.Stdout, "  endpoints      %s vs %s\n", terminalText(plan.EndpointA.Label), terminalText(plan.EndpointB.Label))
		fmt.Fprintf(os.Stdout, "  depths         %v\n", plan.Depths)
		fmt.Fprintf(os.Stdout, "  round_order    %v\n", plan.RoundOrder)
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}
