package experiment

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/record"
)

func TestSealPrivateContentRejectsPartialDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := SealPrivateContent(dir); err == nil {
		t.Fatal("silently sealed only the top-level file")
	}
}

func TestDepthRejectsUnsealedOrUnplannedColdEvidence(t *testing.T) {
	model := record.ModelIdentity{Resolved: "sample"}
	plan, err := NewDepthPlan(model, "dev", []int{2048}, SealedContentDescriptor{Kind: "synthetic"}, 60)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	step := DepthStepObservation{TargetTokens: 2048, PromptTokens: 2048, Outcome: "measured",
		CacheKnown: true, CachedTokens: &zero, PrefillSeconds: 5}
	check := func(report DepthReport, target int) {
		t.Helper()
		if state, reason := report.SatisfiesColdPrefillRequirement(target, 10, false); state != "unresolved" {
			t.Errorf("unexpected %s: %s", state, reason)
		}
	}
	report := AnalyzeDepth(plan, []DepthStepObservation{step})
	report.Plan.DeviceKey = "changed"
	check(report, 2048)
	check(AnalyzeDepth(plan, []DepthStepObservation{step, step}), 2048)
	unplanned := step
	unplanned.TargetTokens = 1024
	check(AnalyzeDepth(plan, []DepthStepObservation{unplanned}), 1024)
	step.PrefillSeconds = 0
	missing := AnalyzeDepth(plan, []DepthStepObservation{step})
	check(missing, 2048)
	if !strings.Contains(missing.Summary, "measured=0") {
		t.Errorf("missing duration counted as measured: %s", missing.Summary)
	}
	step.PrefillSeconds = math.MaxFloat64
	if seconds, ok := ProjectColdPrefillSeconds([]DepthStepObservation{step}, 4096); ok {
		t.Errorf("overflow produced a projection of %g seconds", seconds)
	}
}

func TestNewDepthPlanRequiresConsistentContent(t *testing.T) {
	for _, content := range []SealedContentDescriptor{
		{Kind: "real", ByteLength: 1},
		{Kind: "real", SHA256: "sha256:abc", ByteLength: 1},
		{Kind: "real", SHA256: OutputDigest("x")},
		{Kind: "synthetic", ByteLength: 1},
	} {
		if _, err := NewDepthPlan(record.ModelIdentity{Resolved: "sample"}, "dev", []int{1024}, content, 0); err == nil {
			t.Errorf("accepted invalid descriptor %+v", content)
		}
	}
}

func TestSealPrivateContentAndDepthPlanProjectionAndGating(t *testing.T) {
	dir := t.TempDir()
	secretText := "PRIVATE_PROPRIETARY_CODE_SHOULD_NEVER_BE_STORED_IN_RECEIPT"
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(secretText), 0o600); err != nil {
		t.Fatal(err)
	}
	desc, err := SealPrivateContent(dir)
	if err != nil {
		t.Fatalf("SealPrivateContent: %v", err)
	}
	if desc.Kind != "real" || !strings.HasPrefix(desc.SHA256, "sha256:") || desc.ByteLength != int64(len(secretText)) {
		t.Fatalf("unexpected descriptor: %+v", desc)
	}

	plan, err := NewDepthPlan(record.ModelIdentity{Resolved: "qwen3"}, "dev1", []int{2048, 32768, 131072, 245760}, desc, 10800)
	if err != nil {
		t.Fatalf("NewDepthPlan: %v", err)
	}
	zero, hit := 0, 512
	measured := []DepthStepObservation{
		{TargetTokens: 2048, Outcome: "measured", PromptTokens: 2048, PrefillSeconds: 10, CacheKnown: true, CachedTokens: &zero},
		{TargetTokens: 32768, Outcome: "measured", PromptTokens: 32768, PrefillSeconds: 400, CacheKnown: true, CachedTokens: &zero},
	}
	proj, ok := ProjectColdPrefillSeconds(measured, 245760)
	if !ok || proj < 3000 {
		t.Fatalf("projected cold prefill = (%.2f, %v), want >=3000s", proj, ok)
	}

	// Non-zero cache invalidates cold prefill; skipped step stays unresolved with its projected estimate.
	rep := AnalyzeDepth(plan, []DepthStepObservation{
		measured[0],
		{TargetTokens: 32768, Outcome: "measured", PromptTokens: 32768, PrefillSeconds: 5, CacheKnown: true, CachedTokens: &hit},
		{TargetTokens: 245760, Outcome: "skipped_projected_over_limit", ProjectedPrefillSeconds: &proj, Reason: "over step time limit"},
	})
	if rep.Steps[1].Outcome != "cache_invalid" {
		t.Fatalf("cached step must be invalidated: %+v", rep.Steps[1])
	}
	if st, _ := rep.SatisfiesColdPrefillRequirement(32768, 60, true); st != "unresolved" {
		t.Fatalf("cache_invalid step state = %q, want unresolved", st)
	}
	if st, why := rep.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "unresolved" || !strings.Contains(why, "over step time limit") {
		t.Fatalf("skipped_projected_over_limit = (%q, %q), want (unresolved, with reason)", st, why)
	}

	// Synthetic plan cannot satisfy real-content requirement.
	synthPlan, _ := NewDepthPlan(record.ModelIdentity{Resolved: "qwen3"}, "dev1", []int{2048}, SealedContentDescriptor{Kind: "synthetic"}, 0)
	synthRep := AnalyzeDepth(synthPlan, []DepthStepObservation{measured[0]})
	if st, _ := synthRep.SatisfiesColdPrefillRequirement(2048, 60, true); st != "unresolved" {
		t.Fatalf("synthetic plan satisfied real-content requirement: %q", st)
	}
}

func TestSatisfiesColdPrefillThreeRowFixtureAndUnderTargetPrompt(t *testing.T) {
	realContent := SealedContentDescriptor{Kind: "real", SHA256: OutputDigest(strings.Repeat("x", 4096)), ByteLength: 4096}
	plan, err := NewDepthPlan(record.ModelIdentity{Resolved: "qwen3"}, "dev1", []int{245760}, realContent, 1800)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	proj := 5400.0

	// Row 1: measured cold within limit -> established.
	within := AnalyzeDepth(plan, []DepthStepObservation{{
		TargetTokens: 245760, Outcome: "measured", PromptTokens: 245760,
		PrefillSeconds: 900, CacheKnown: true, CachedTokens: &zero,
	}})
	if st, _ := within.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "established" {
		t.Fatalf("measured <= limit state = %q, want established", st)
	}

	// Row 2: measured cold over limit -> disproven.
	over := AnalyzeDepth(plan, []DepthStepObservation{{
		TargetTokens: 245760, Outcome: "measured", PromptTokens: 245760,
		PrefillSeconds: 2100, CacheKnown: true, CachedTokens: &zero,
	}})
	if st, _ := over.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "disproven" {
		t.Fatalf("measured > limit state = %q, want disproven", st)
	}

	// Row 3: skipped_projected_over_limit -> unresolved (NEVER disproven), preserving estimate and reason.
	skipped := AnalyzeDepth(plan, []DepthStepObservation{{
		TargetTokens: 245760, Outcome: "skipped_projected_over_limit",
		ProjectedPrefillSeconds: &proj, Reason: "projected 5400s exceeds 1800s step limit",
	}})
	if st, why := skipped.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "unresolved" || !strings.Contains(why, "5400") {
		t.Fatalf("skipped_projected_over_limit = (%q, %q), want (unresolved, containing projected estimate)", st, why)
	}

	// Under-target prompt tokens: refuse to qualify target and report actual prompt token count.
	under := AnalyzeDepth(plan, []DepthStepObservation{{
		TargetTokens: 245760, Outcome: "measured", PromptTokens: 180000,
		PrefillSeconds: 600, CacheKnown: true, CachedTokens: &zero,
	}})
	if st, why := under.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "unresolved" || !strings.Contains(why, "180000") {
		t.Fatalf("under-target prompt = (%q, %q), want (unresolved, reporting actual 180000 tokens)", st, why)
	}

	// DecisionEvidence converts steps cleanly for internal/decision evaluation.
	ev := skipped.DecisionEvidence()
	if ev.ContentKind != "real" || len(ev.Steps) != 1 || ev.Steps[0].ProjectedPrefillSeconds == nil {
		t.Fatalf("DecisionEvidence unexpected: %+v", ev)
	}
	evWithin := within.DecisionEvidence()
	if len(evWithin.Steps) != 1 || evWithin.Steps[0].CachedTokens == nil || *evWithin.Steps[0].CachedTokens != 0 {
		t.Fatalf("DecisionEvidence within unexpected: %+v", evWithin)
	}
}

func TestDepthDecisionNamesPagingOnlyAtMeasuredTarget(t *testing.T) {
	plan, err := NewDepthPlan(record.ModelIdentity{Resolved: "sample"}, "dev", []int{512, 1024}, SealedContentDescriptor{Kind: "synthetic"}, 60)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	paging := device.ProcPagingCounters{Pswpin: 1}.Subtract(device.ProcPagingCounters{}, "cold_prompt")
	report := AnalyzeDepth(plan, []DepthStepObservation{
		{TargetTokens: 512, PromptTokens: 512, Outcome: "measured", CacheKnown: true, CachedTokens: &zero, PrefillSeconds: 1},
		{TargetTokens: 1024, PromptTokens: 1024, Outcome: "measured", CacheKnown: true, CachedTokens: &zero, PrefillSeconds: 2, Paging: &paging, Paged: true},
	})
	for _, tc := range []struct {
		target, limit int
		state         string
		warning       bool
	}{
		{512, 3, "established", false}, {1024, 3, "established", true}, {1024, 1, "disproven", true}, {2048, 3, "unresolved", false},
	} {
		state, reason := report.SatisfiesColdPrefillRequirement(tc.target, float64(tc.limit), false)
		if state != tc.state || strings.Contains(reason, "paging signal") != tc.warning {
			t.Errorf("target %d limit %d: %s %s", tc.target, tc.limit, state, reason)
		}
	}
}
