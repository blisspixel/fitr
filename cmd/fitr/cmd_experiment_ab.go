package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const maxExpectedBuildBytes = 64 << 10

func runExperimentAB(ctx context.Context, args []string) int {
	fs := commandFlags("experiment ab")
	labelA := fs.String("a", "build-a", "label for endpoint A")
	labelB := fs.String("b", "build-b", "label for endpoint B")
	digestA := fs.String("digest-a", "", "content-addressed artifact digest on endpoint A")
	digestB := fs.String("digest-b", "", "content-addressed artifact digest on endpoint B")
	depthsRaw := fs.String("depths", "0,32768", "comma-separated prompt token depths")
	rounds := fs.Int("rounds", 4, "even number of counterbalanced rounds (2..20)")
	seed := fs.Uint64("seed", 7, "deterministic counterbalancing seed")
	expectedBuildPath := fs.String("expected-build", "", "optional JSON file declaring expected runtime commit/system_info features")
	planOut := fs.String("plan-out", "", "optional path to write sealed A/B plan JSON (mode 0600)")
	live := fs.Bool("live", false, "measure a local llama-server with exact token IDs")
	artifact := fs.String("artifact", "", "local model file reported by the server")
	out := fs.String("out", "", "live report path")
	contentPath := fs.String("content", "", "private local text for equal token prompts")
	stepLimit := fs.Duration("step-time-limit", 3*time.Minute, "timeout per completion")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 || !render.ValidMode(*mode) {
		errPrint("invalid A/B arguments", "", "fitr experiment ab --a build-a --b build-b --digest-a sha256:... --digest-b sha256:... --depths 0,32768 --rounds 4 [--expected-build PATH]")
		return exitUsage
	}
	depths, err := parsePositiveIntList(*depthsRaw)
	if err != nil {
		errPrint("invalid --depths", err.Error(), "pass comma-separated non-negative token depths")
		return exitUsage
	}
	expectedBuild, code, ok := loadOptionalExpectedBuild(*expectedBuildPath)
	if !ok {
		return code
	}
	if *live {
		return runLiveTiming(ctx, timingOptions{endpoints: []string{*labelA, *labelB}, digests: []string{*digestA, *digestB}, rounds: *rounds, seed: *seed, expected: expectedBuild, targets: depths, limit: *stepLimit, artifact: *artifact, content: *contentPath, plan: *planOut, out: *out, mode: *mode})
	}
	if *out != "" || *artifact != "" || *contentPath != "" || *stepLimit != 3*time.Minute {
		return exitUsage
	}
	plan, err := experiment.NewABPlanWithExpectedBuild(
		experiment.ABEndpointIdentity{Label: *labelA, ArtifactDigest: *digestA},
		experiment.ABEndpointIdentity{Label: *labelB, ArtifactDigest: *digestB},
		depths, *rounds, *seed, expectedBuild,
	)
	if err != nil {
		errPrint("invalid A/B plan", err.Error(), "")
		return exitUsage
	}
	if !saveTimingJSON(strings.TrimSpace(*planOut), plan) {
		return exitError
	}
	return writeABPlan(plan, render.Resolve(*mode))
}

func loadOptionalExpectedBuild(path string) (*device.ExpectedBuild, int, bool) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, exitOK, true
	}
	raw, err := boundedio.ReadFile(trimmed, maxExpectedBuildBytes)
	if err != nil {
		errPrint("could not read --expected-build", err.Error(), "pass a readable JSON file declaring commit, system_info_contains, or system_info_absent")
		return nil, exitError, false
	}
	if err := strictjson.Validate(raw); err != nil {
		errPrint("invalid --expected-build JSON", err.Error(), "")
		return nil, exitUsage, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var exp device.ExpectedBuild
	if err := dec.Decode(&exp); err != nil {
		errPrint("invalid --expected-build JSON", err.Error(), "")
		return nil, exitUsage, false
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		errPrint("invalid --expected-build JSON", "trailing JSON value", "")
		return nil, exitUsage, false
	}
	if strings.TrimSpace(exp.Commit) == "" && len(exp.SystemInfoContains) == 0 && len(exp.SystemInfoAbsent) == 0 {
		errPrint("empty --expected-build", "declare at least one of commit, system_info_contains, or system_info_absent", "")
		return nil, exitUsage, false
	}
	return &exp, exitOK, true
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
		if plan.ExpectedBuild != nil {
			fmt.Fprintf(os.Stdout, "  expected_build commit=%s contains=%v absent=%v\n",
				terminalText(plan.ExpectedBuild.Commit), plan.ExpectedBuild.SystemInfoContains, plan.ExpectedBuild.SystemInfoAbsent)
		}
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}
