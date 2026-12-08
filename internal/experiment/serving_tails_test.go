package experiment

import (
	"math"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
)

func TestServingP95OrderStatisticBoundAt58And59(t *testing.T) {
	// 1 - 0.95^58 = 0.9490 < 0.95 (no bound); 1 - 0.95^59 = 0.9515 >= 0.95 (sample max is 95% upper bound).
	vals58 := make([]int64, 0, 59)
	for i := range 58 {
		vals58 = append(vals58, int64(100+i))
	}
	sum58 := summarizeDistribution(vals58, 58)
	if sum58.P95Millis == nil || sum58.P95EstimateKind != "interpolated_point_estimate" {
		t.Fatalf("n=58 p95 estimate = %+v, want interpolated_point_estimate", sum58)
	}
	if sum58.P95UpperBound95Millis != nil {
		t.Fatalf("n=58 must not emit a 95%% upper bound for p95, got %v", *sum58.P95UpperBound95Millis)
	}
	if !strings.Contains(sum58.ScopeNote, "at least 59") {
		t.Fatalf("n=58 scope note = %q, want 59-sample requirement", sum58.ScopeNote)
	}

	vals59 := append(vals58, 500)
	sum59 := summarizeDistribution(vals59, 59)
	if sum59.P95Millis == nil || sum59.P95EstimateKind != "interpolated_point_estimate" {
		t.Fatalf("n=59 p95 estimate = %+v", sum59)
	}
	if sum59.P95UpperBound95Millis == nil || *sum59.P95UpperBound95Millis != 500 {
		t.Fatalf("n=59 p95 upper bound = %v, want sample max 500", sum59.P95UpperBound95Millis)
	}
	if !strings.Contains(sum59.ScopeNote, "59 timed of 59 evaluated") || !strings.Contains(sum59.ScopeNote, "independent observations") {
		t.Fatalf("n=59 scope note = %q", sum59.ScopeNote)
	}
}

func serving63Plan(t *testing.T) (ServingPlan, ConcurrencyObservation) {
	t.Helper()
	model := record.ModelIdentity{
		Requested: "qwen3:8b", Resolved: "qwen3:8b", Backend: "llama-server", Runtime: "llama-server",
		Kind: "digest", Value: "sha256:abc", ContentAddressed: true, Binding: record.IdentityBindingRuntime,
	}
	plan, err := NewServingPlan(model, "dev-1", 4, 63, 0, 8192)
	if err != nil {
		t.Fatal(err)
	}
	deadline := int64(1000)
	plan.TTFTDeadlineMillis = &deadline
	plan.PlanSHA256, err = servingPlanDigest(plan)
	if err != nil {
		t.Fatal(err)
	}
	conc := ConcurrencyObservation{DeclaredLevel: 4, State: ConcurrencyVerified, Backend: "llama-server", Evidence: "slots=4"}
	return plan, conc
}

func serving59BaseObservations() []ServingRequestObservation {
	obs := make([]ServingRequestObservation, 0, 63)
	for i := range 59 {
		ttft := int64(400)
		obs = append(obs, ServingRequestObservation{
			Index: i + 1, QueueDurationMillis: 5, ServerDurationMillis: 600,
			TTFTMillis: &ttft, PromptTokens: 32, CompletionTokens: 16,
			AcceptedOutcome: i < 58, // 1 timed result was wrong -> 58/63 accepted
		})
	}
	return obs
}

func assertServing63TTFT(t *testing.T, label string, rep ServingReport) {
	t.Helper()
	if rep.TTFT == nil || rep.TTFT.P95Millis == nil || *rep.TTFT.P95Millis != 400 ||
		rep.TTFT.SampleSize != 59 || rep.TTFT.EvaluatedCount != 63 {
		t.Fatalf("%s TTFT = %+v, want p95=400 over 59 timed of 63 evaluated", label, rep.TTFT)
	}
}

func TestServing63FixtureConfirmedPreTokenTimeouts(t *testing.T) {
	plan, conc := serving63Plan(t)
	obs := serving59BaseObservations()
	for i := range 4 {
		obs = append(obs, ServingRequestObservation{
			Index: 60 + i, QueueDurationMillis: 5, ServerDurationMillis: 1000,
			PreTokenTimeout: true, AcceptedOutcome: false, RefusalOrFault: "pre-token timeout",
		})
	}
	rep, err := AnalyzeServing(plan, conc, obs, 10000)
	if err != nil {
		t.Fatal(err)
	}
	assertServing63TTFT(t, "timeout fixture", rep)
	dl := rep.TTFTDeadline
	if dl == nil || dl.MetCount != 59 || math.Abs(dl.MetRate-59.0/63.0) > 0.0005 ||
		dl.ConfirmedMissCount != 4 || dl.PreTokenTimeoutCount != 4 || dl.UnknownOutcomeCount != 0 ||
		dl.AcceptedCount != 58 || math.Abs(dl.AcceptedRate-58.0/63.0) > 0.0005 {
		t.Fatalf("timeout fixture deadline = %+v", dl)
	}
}

func TestServing63FixtureInstrumentationGapsStayUnknown(t *testing.T) {
	plan, conc := serving63Plan(t)
	obs := serving59BaseObservations()
	for i := range 4 {
		obs = append(obs, ServingRequestObservation{
			Index: 60 + i, QueueDurationMillis: 5, ServerDurationMillis: 600,
			TimingUnavailable: true, AcceptedOutcome: false, RefusalOrFault: "instrumentation gap",
		})
	}
	rep, err := AnalyzeServing(plan, conc, obs, 10000)
	if err != nil {
		t.Fatal(err)
	}
	assertServing63TTFT(t, "unknown fixture", rep)
	dl := rep.TTFTDeadline
	if dl == nil || dl.ConfirmedMissCount != 0 || dl.PreTokenTimeoutCount != 0 ||
		dl.UnknownOutcomeCount != 4 || dl.MetCount != 59 || dl.AcceptedCount != 58 {
		t.Fatalf("unknown fixture deadline = %+v, want 0 confirmed misses and 4 unknown outcomes", dl)
	}
}
