package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/render"
)

type vllmScrapeInput struct {
	At     time.Time `json:"declared_scraped_at"`
	SHA256 string    `json:"scrape_sha256"`
}

type vllmCounterView struct {
	experiment.VLLMCounterReport
	Before vllmScrapeInput `json:"before_scrape"`
	After  vllmScrapeInput `json:"after_scrape"`
}

func cmdExperimentVLLMCounters(ctx context.Context, args []string) int {
	fs := commandFlags("experiment vllm-counters")
	model := fs.String("model", "", "exact model_name label to select")
	deployment := fs.String("deployment", "", "declared deployment SHA-256")
	beforeTime := fs.String("before-at", "", "declared earlier scrape time (RFC3339)")
	afterTime := fs.String("after-at", "", "declared later scrape time (RFC3339)")
	display := fs.String("display", "auto", "auto|rich|plain|json|none")
	if code, ok := parseCommandFlags(fs, args); !ok {
		return code
	}
	start, startErr := time.Parse(time.RFC3339Nano, *beforeTime)
	end, endErr := time.Parse(time.RFC3339Nano, *afterTime)
	if fs.NArg() != 2 || *model == "" || !validDiscoveryDigest(*deployment) ||
		startErr != nil || endErr != nil || !end.After(start) || !render.ValidMode(*display) {
		errPrint("invalid vLLM scrape window", "", "pass two scrapes, --model, --deployment and ordered --before-at / --after-at times")
		return exitUsage
	}
	if ctx.Err() != nil {
		return exitInterrupt
	}
	view, err := makeVLLMCounterView(fs.Arg(0), fs.Arg(1), *model, *deployment, start, end)
	if err != nil {
		errPrint("could not compare vLLM counters", err.Error(), "")
		return exitError
	}
	if ctx.Err() != nil {
		return exitInterrupt
	}
	return writeVLLMCounterView(view, render.Resolve(*display))
}

func makeVLLMCounterView(beforePath, afterPath, model, deployment string, beforeAt, afterAt time.Time) (vllmCounterView, error) {
	before, err := boundedio.ReadFile(beforePath, experiment.VLLMScrapeLimit)
	if err != nil {
		return vllmCounterView{}, fmt.Errorf("could not read earlier scrape: %w", err)
	}
	after, err := boundedio.ReadFile(afterPath, experiment.VLLMScrapeLimit)
	if err != nil {
		return vllmCounterView{}, fmt.Errorf("could not read later scrape: %w", err)
	}
	report, err := experiment.CompareVLLMCounters(bytes.NewReader(before), bytes.NewReader(after), model, deployment)
	if err != nil {
		return vllmCounterView{}, err
	}
	return vllmCounterView{
		VLLMCounterReport: report,
		Before:            vllmScrapeInput{At: beforeAt.UTC(), SHA256: fmt.Sprintf("sha256:%x", sha256.Sum256(before))},
		After:             vllmScrapeInput{At: afterAt.UTC(), SHA256: fmt.Sprintf("sha256:%x", sha256.Sum256(after))},
	}, nil
}

func writeVLLMCounterView(view vllmCounterView, mode string) int {
	switch mode {
	case "none":
		return exitOK
	case "json":
		return writeExperimentJSON(view)
	}
	fmt.Fprintln(os.Stdout, "vLLM counter window")
	render.Field(os.Stdout, "  ", 2, "Deployment continuity unverified", render.Width())
	for _, row := range view.Observations {
		heading := strings.TrimPrefix(row.Metric, "vllm:")
		if row.FinishReason != "" {
			heading += " (" + row.FinishReason + ")"
		}
		if row.SeriesSHA256 != "" {
			heading += " [" + strings.TrimPrefix(row.SeriesSHA256, "sha256:")[:12] + "]"
		}
		render.Field(os.Stdout, "  ", 2, heading, render.Width())
		render.Field(os.Stdout, "    ", 4, vllmCounterSummary(row), render.Width())
	}
	return exitOK
}

func vllmCounterSummary(row experiment.VLLMCounterObservation) string {
	if row.NetIncrease != nil {
		return fmt.Sprintf("%d to %d (+%d)", *row.Before, *row.After, *row.NetIncrease)
	}
	switch row.State {
	case "decreased":
		return fmt.Sprintf("%d to %d (decreased)", *row.Before, *row.After)
	case "missing_before":
		return fmt.Sprintf("unmeasured to %d", *row.After)
	case "missing_after":
		return fmt.Sprintf("%d to unmeasured", *row.Before)
	default:
		return "unmeasured at both scrapes"
	}
}
