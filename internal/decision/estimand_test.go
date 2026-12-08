package decision

import (
	"math"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/analysis"
)

func TestPerformanceEstimandWorkedExampleMeanVsNextRequest(t *testing.T) {
	// Issue #192 worked example: 5 repeats, mean 0.80 s, SD 0.10 s, at_most 1.0 s.
	// Mean 95% t interval upper bound: 0.80 + 2.776445 * 0.10 / sqrt(5) = 0.9242 -> established.
	// Next-request 95% prediction upper bound: 0.80 + 2.776445 * 0.10 * sqrt(1 + 1/5) = 1.1041 -> unresolved.
	meanVal := 0.80
	sdVal := 0.10
	obs := analysis.PerformanceObservation{
		Status:      analysis.StatusAvailable,
		Estimate:    &meanVal,
		SD:          &sdVal,
		SampleCount: 5,
		Unit:        analysis.UnitSeconds,
		Supports:    []analysis.SupportClaim{analysis.ClaimLoadedUncachedTTFT},
	}
	report := analysis.Report{
		Performance: analysis.Performance{TTFTSeconds: obs},
	}
	limit := 1.0

	// Legacy spec without estimand defaults to mean and names "mean" in reason & JSON.
	meanReq := PerformanceRequirement{Metric: MetricLoadedTTFT, AtMost: &limit}
	if err := meanReq.validate(); err != nil {
		t.Fatal(err)
	}
	meanRes := evaluatePerformance(report, "ttft_mean", meanReq)
	if meanRes.State != RequirementEstablished || meanRes.Estimand != EstimandMean {
		t.Fatalf("mean result = %+v, want established with estimand=mean", meanRes)
	}
	if meanRes.IntervalHigh == nil || math.Abs(*meanRes.IntervalHigh-0.924166) > 0.001 {
		t.Fatalf("mean upper bound = %v, want ~0.924", meanRes.IntervalHigh)
	}
	if !strings.Contains(meanRes.Reason, "mean loaded_ttft_seconds") {
		t.Fatalf("mean reason must name estimand: %q", meanRes.Reason)
	}

	// Next-request prediction interval on the same observation stays unresolved (~1.104 > 1.0).
	nextReq := PerformanceRequirement{Metric: MetricLoadedTTFT, Estimand: EstimandNextRequest, AtMost: &limit}
	if err := nextReq.validate(); err != nil {
		t.Fatal(err)
	}
	nextRes := evaluatePerformance(report, "ttft_next", nextReq)
	if nextRes.State != RequirementUnresolved || nextRes.Estimand != EstimandNextRequest {
		t.Fatalf("next_request result = %+v, want unresolved with estimand=next_request", nextRes)
	}
	if nextRes.IntervalHigh == nil || math.Abs(*nextRes.IntervalHigh-1.10414) > 0.001 {
		t.Fatalf("next_request upper bound = %v, want ~1.104", nextRes.IntervalHigh)
	}
	if !strings.Contains(nextRes.Reason, "next-request loaded_ttft_seconds prediction") {
		t.Fatalf("next_request reason = %q", nextRes.Reason)
	}

	// Single sample refuses next_request prediction interval rather than inventing zero width.
	single := obs
	single.SampleCount = 1
	single.SD = nil
	singleReport := analysis.Report{Performance: analysis.Performance{TTFTSeconds: single}}
	singleNext := evaluatePerformance(singleReport, "ttft_next_1", nextReq)
	if singleNext.State != RequirementUnresolved || !strings.Contains(singleNext.Reason, "at least 2") {
		t.Fatalf("single-sample next_request = %+v, want unresolved sample-size refusal", singleNext)
	}

	// Unknown estimand is rejected during spec validation.
	bad := PerformanceRequirement{Metric: MetricDecodeTPS, Estimand: "p95", AtLeast: &limit}
	if err := bad.validate(); err == nil {
		t.Fatal("unsupported estimand unexpectedly validated")
	}
}
