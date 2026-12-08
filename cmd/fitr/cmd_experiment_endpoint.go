package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/openaicompat"
	"github.com/blisspixel/fitr/internal/render"
)

func cmdExperimentEndpoint(ctx context.Context, args []string) int {
	fs := commandFlags("experiment endpoint")
	endpoint := fs.String("endpoint", "", "explicit HTTPS base URL or loopback HTTP base URL")
	approval := fs.String("plan", "", "approve the exact preview SHA-256 and send the synthetic requests")
	requests := fs.Int("n", 3, "number of synthetic requests (1..20)")
	timeout := fs.Int("timeout", 10, "request deadline in seconds (1..30)")
	sizeClass := fs.String("size-class", "", "optional synthetic prompt size class: small|medium|large|mixed")
	arrivalMS := fs.Int64("arrival-ms", 0, "optional fixed arrival spacing in milliseconds")
	scheduleSeed := fs.Int64("schedule-seed", 0, "optional deterministic seed for arrival jitter and mixed size classes")
	scheduleTolMS := fs.Int64("schedule-tolerance-ms", 0, "maximum client dispatch lag in milliseconds before missed_schedule")
	targetTTFTMS := fs.Int64("target-ttft-ms", 0, "optional client first-token latency target in milliseconds")
	targetLatencyMS := fs.Int64("target-latency-ms", 0, "optional client dispatch-to-completion latency target in milliseconds")
	mode := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 || *endpoint == "" || !render.ValidMode(*mode) {
		errPrint("endpoint experiment needs one model and an explicit --endpoint", "", "fitr experiment endpoint --help")
		return exitUsage
	}
	model := fs.Arg(0)
	if strings.TrimSpace(model) == "" || len(model) > 256 || terminalText(model) != model {
		errPrint("invalid endpoint model identifier", "", "use the exact served model identifier")
		return exitUsage
	}
	client, err := openaicompat.NewEndpointProbe(*endpoint)
	if err != nil {
		errPrint("invalid endpoint configuration", "", "use HTTPS or loopback HTTP without credentials in the URL")
		return exitUsage
	}
	plan, err := experiment.NewScheduledEndpointPlan(client.URL(), model, *requests, *timeout, experiment.EndpointScheduleOptions{
		SizeClass:           *sizeClass,
		ArrivalIntervalMS:   *arrivalMS,
		ScheduleSeed:        *scheduleSeed,
		ScheduleToleranceMS: *scheduleTolMS,
		TargetTTFTMS:        *targetTTFTMS,
		TargetLatencyMS:     *targetLatencyMS,
	})
	if err != nil {
		errPrint("invalid endpoint plan", err.Error(), "fitr experiment endpoint --help")
		return exitUsage
	}
	if *approval == "" {
		return writeEndpointPreview(plan, client.URL(), model, render.Resolve(*mode))
	}
	if *approval != plan.Digest {
		errPrint("endpoint plan did not match", "", "preview the same endpoint, model, request count and deadline")
		return exitUsage
	}
	return runEndpointProbe(ctx, client, model, plan, render.Resolve(*mode))
}

func runEndpointProbe(ctx context.Context, client *openaicompat.Client, model string, plan experiment.EndpointPlan, mode string) int {
	report, err := experiment.ProbeEndpoint(ctx, client, model, plan)
	if err != nil {
		if ctx.Err() != nil {
			errPrint("endpoint experiment interrupted", "partial observations were discarded", "")
			return exitInterrupt
		}
		errPrint("could not measure endpoint", err.Error(), "")
		return exitError
	}
	if code := writeEndpointReport(report, mode); code != exitOK {
		return code
	}
	switch report.Disposition {
	case "failed":
		return exitGates
	case "unresolved", "missed_schedule":
		return exitUnresolved
	}
	return exitOK
}

func writeEndpointPreview(plan experiment.EndpointPlan, endpoint, model, mode string) int {
	switch mode {
	case "none":
	case "json":
		return writeExperimentJSON(struct {
			experiment.EndpointPlan
			Endpoint string `json:"endpoint"`
			Model    string `json:"model"`
		}{plan, endpoint, model})
	default:
		fmt.Fprintf(os.Stdout, "Endpoint preview (no network requests)\n  endpoint  %s\n  model     %s\n",
			terminalText(endpoint), terminalText(model))
		fmt.Fprintf(os.Stdout, "  traffic   %d synthetic requests, %ds each, at most %d requested output tokens each\n", plan.Requests, plan.TimeoutSeconds, plan.OutputCap)
		if plan.SizeClass != "" {
			fmt.Fprintf(os.Stdout, "  sizes     %s\n", plan.SizeClass)
		}
		if plan.ArrivalIntervalMS > 0 {
			fmt.Fprintf(os.Stdout, "  schedule  %d ms spacing, tolerance %d ms\n", plan.ArrivalIntervalMS, plan.ScheduleToleranceMS)
		}
		if plan.TargetLatencyMS > 0 || plan.TargetTTFTMS > 0 {
			var parts []string
			if plan.TargetLatencyMS > 0 {
				parts = append(parts, fmt.Sprintf("latency<=%dms", plan.TargetLatencyMS))
			}
			if plan.TargetTTFTMS > 0 {
				parts = append(parts, fmt.Sprintf("ttft<=%dms", plan.TargetTTFTMS))
			}
			fmt.Fprintf(os.Stdout, "  targets   %s\n", strings.Join(parts, " "))
		}
		fmt.Fprintf(os.Stdout, "  approve   repeat these arguments with --plan %s\n", plan.Digest)
	}
	return exitOK
}

func writeEndpointReport(report experiment.EndpointReport, mode string) int {
	switch mode {
	case "none":
	case "json":
		return writeExperimentJSON(report)
	default:
		fmt.Fprintf(os.Stdout, "Endpoint exact-marker probe   %s\n", report.Disposition)
		fmt.Fprintln(os.Stdout, "  Dispatch-to-response duration measured at the client")
		if report.Counts != nil {
			targetSummary := "unconfigured"
			if report.Counts.LatencyTargetsMet != nil {
				targetSummary = fmt.Sprintf("%d/%d", *report.Counts.LatencyTargetsMet, report.Counts.Evaluated)
			}
			fmt.Fprintf(os.Stdout, "  counts    completions=%d/%d  targets_met=%s  verified=%d/%d\n",
				report.Counts.Completions, report.Counts.Evaluated, targetSummary,
				report.Counts.VerifiedMatches, report.Counts.Evaluated)
		}
		if report.ScheduleDisposition == "missed_schedule" {
			fmt.Fprintln(os.Stdout, "  schedule  missed_schedule (client could not hold declared arrival timing; no capacity claim follows)")
		}
		for _, obs := range report.Observations {
			fmt.Fprintf(os.Stdout, "  request %2d  %6d ms  %s", obs.Request, obs.DurationMS, obs.Outcome)
			if obs.HTTPStatus != 0 {
				fmt.Fprintf(os.Stdout, " (HTTP %d)", obs.HTTPStatus)
			}
			fmt.Fprintln(os.Stdout)
		}
	}
	return exitOK
}

func writeExperimentJSON(value any) int {
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		errPrint("could not write JSON report", "", "")
		return exitError
	}
	return exitOK
}
