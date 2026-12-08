package experiment

import (
	"math"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
)

func TestZeroDivergenceUpperBoundExactAtN3(t *testing.T) {
	b, ok := ZeroDivergenceUpperBound95(3)
	if !ok {
		t.Fatal("expected ok at n=3")
	}
	want := 1 - math.Pow(0.05, 1.0/3.0)
	if math.Abs(b-want) > 1e-12 || math.Abs(b-0.6316) > 0.001 {
		t.Fatalf("n=3 bound = %.6f, want ~0.6316", b)
	}
}

func newDigestTestPlan(t *testing.T) (ServingPlan, ConcurrencyObservation) {
	t.Helper()
	basePlan, err := NewServingPlan(record.ModelIdentity{Resolved: "qwen3:8b"}, "dev-1", 4, 3, 0, 4096)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := SealServingPlanOptions(basePlan, 3, []string{"VLLM_BATCH_INVARIANT=1"})
	if err != nil {
		t.Fatal(err)
	}
	return plan, ConcurrencyObservation{DeclaredLevel: 4, State: ConcurrencyDeclared, Backend: "llama-server"}
}

func TestServingDigestAgreementAgreedAndLowNBound(t *testing.T) {
	plan, concObs := newDigestTestPlan(t)
	dA := OutputDigest("exact output A")
	zero, hit := 0, 64
	reqs := []ServingRequestObservation{
		{Index: 1, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &zero},
		{Index: 2, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &hit},
		{Index: 3, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &hit},
		{Index: 4, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &hit},
		{Index: 5, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &hit},
		{Index: 6, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA, CachedTokens: &hit},
	}
	rep, err := AnalyzeServing(plan, concObs, reqs, 1000)
	if err != nil {
		t.Fatal(err)
	}
	da := rep.DigestAgreement
	if da == nil || da.Disposition != "agreed" || da.CacheState != "mixed" {
		t.Fatalf("digest_agreement = %+v, want agreed/mixed", da)
	}
	if strings.Contains(strings.ToLower(da.Summary), "deterministic") {
		t.Fatalf("summary must never say deterministic: %q", da.Summary)
	}
	if !strings.Contains(da.Summary, "0.63") || !strings.Contains(da.Summary, "declared") {
		t.Fatalf("summary should state 0.63 bound and declared flags: %q", da.Summary)
	}
}

func TestServingDigestAgreementDivergenceDispositions(t *testing.T) {
	plan, concObs := newDigestTestPlan(t)
	dA, dB := OutputDigest("exact output A"), OutputDigest("exact output B")

	concReqs := []ServingRequestObservation{
		{Index: 1, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA},
		{Index: 2, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA},
		{Index: 3, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA},
		{Index: 4, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dB},
	}
	rep, err := AnalyzeServing(plan, concObs, concReqs, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if rep.DigestAgreement.Disposition != "concurrent_divergence" || rep.DigestAgreement.CacheState != "unknown" {
		t.Fatalf("got %+v, want concurrent_divergence with unknown cache", rep.DigestAgreement)
	}

	seqReqs := []ServingRequestObservation{
		{Index: 1, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA},
		{Index: 2, IsSequentialControl: true, ServerDurationMillis: 100, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dB},
		{Index: 3, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dA},
		{Index: 4, ServerDurationMillis: 120, CompletionTokens: 10, AcceptedOutcome: true, OutputSHA256: dB},
	}
	rep, err = AnalyzeServing(plan, concObs, seqReqs, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if rep.DigestAgreement.Disposition != "runtime_nondeterminism" {
		t.Fatalf("got %+v, want runtime_nondeterminism", rep.DigestAgreement)
	}
}
