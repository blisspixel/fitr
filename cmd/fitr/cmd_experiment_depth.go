package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/atomicfile"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

func cmdExperimentDepth(args []string) int {
	fs := commandFlags("experiment depth")
	targetsRaw := fs.String("targets", "2048,32768", "comma-separated ascending prompt token targets")
	contentPath := fs.String("content", "", "optional private file or directory hashed by SHA-256 only (never stored)")
	stepLimitRaw := fs.String("step-time-limit", "3h", "maximum projected cold-prefill duration per step (e.g. 30m, 3h)")
	deviceKey := fs.String("device-key", "local", "declared device comparability key")
	planOut := fs.String("plan-out", "", "optional path to write sealed depth plan JSON (mode 0600)")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 || !render.ValidMode(*mode) {
		errPrint("depth experiment needs one model", "", "fitr experiment depth <model> --targets 2048,32768 [--content PATH]")
		return exitUsage
	}
	targets, err := parsePositiveIntList(*targetsRaw)
	if err != nil {
		errPrint("invalid --targets", err.Error(), "pass ascending comma-separated positive token counts")
		return exitUsage
	}
	stepLimit, err := time.ParseDuration(strings.TrimSpace(*stepLimitRaw))
	if err != nil || stepLimit < 0 || stepLimit%time.Second != 0 {
		errPrint("invalid --step-time-limit", *stepLimitRaw, "use a non-negative whole number of seconds, such as 30m or 3h")
		return exitUsage
	}
	contentDesc, err := experiment.SealPrivateContent(*contentPath)
	if err != nil {
		errPrint("could not seal --content", err.Error(), "pass a regular file or directory without symlinks")
		return exitError
	}
	plan, err := experiment.NewDepthPlan(
		record.ModelIdentity{Resolved: strings.TrimSpace(fs.Arg(0))},
		*deviceKey, targets, contentDesc, int64(stepLimit/time.Second),
	)
	if err != nil {
		errPrint("invalid depth plan", err.Error(), "")
		return exitUsage
	}
	if out := strings.TrimSpace(*planOut); out != "" {
		raw, err := json.MarshalIndent(plan, "", "  ")
		if err != nil || atomicfile.Write(out, append(raw, '\n'), 0o600) != nil {
			errPrint("could not write depth plan", out, "")
			return exitError
		}
	}
	return writeDepthPlan(plan, render.Resolve(*mode))
}

func writeDepthPlan(plan experiment.DepthPlan, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(plan)
	default:
		fmt.Fprintln(os.Stdout, "Depth ladder plan (sealed; no network requests)")
		fmt.Fprintf(os.Stdout, "  model          %s\n", terminalText(plan.Model.Resolved))
		fmt.Fprintf(os.Stdout, "  content        %s (%d bytes)\n", plan.Content.Kind, plan.Content.ByteLength)
		fmt.Fprintf(os.Stdout, "  targets        %v\n", plan.Targets)
		fmt.Fprintf(os.Stdout, "  step_limit_s   %d\n", plan.StepTimeLimitSeconds)
		fmt.Fprintf(os.Stdout, "  plan_sha256    %s\n", plan.PlanSHA256)
		return exitOK
	}
}

func parsePositiveIntList(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, errors.New("empty entry in integer list")
		}
		v, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("invalid integer %q", p)
		}
		out = append(out, v)
	}
	return out, nil
}
