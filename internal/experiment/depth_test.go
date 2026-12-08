package experiment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
)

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

	// Non-zero cache invalidates cold prefill; skipped step disproves limit requirement.
	rep := AnalyzeDepth(plan, []DepthStepObservation{
		measured[0],
		{TargetTokens: 32768, Outcome: "measured", PromptTokens: 32768, PrefillSeconds: 5, CacheKnown: true, CachedTokens: &hit},
		{TargetTokens: 245760, Outcome: "skipped_projected_over_limit", ProjectedPrefillSeconds: &proj},
	})
	if rep.Steps[1].Outcome != "cache_invalid" {
		t.Fatalf("cached step must be invalidated: %+v", rep.Steps[1])
	}
	if st, _ := rep.SatisfiesColdPrefillRequirement(32768, 60, true); st != "unresolved" {
		t.Fatalf("cache_invalid step state = %q, want unresolved", st)
	}
	if st, _ := rep.SatisfiesColdPrefillRequirement(245760, 1800, true); st != "disproven" {
		t.Fatalf("skipped_projected_over_limit state = %q, want disproven", st)
	}

	// Synthetic plan cannot satisfy real-content requirement.
	synthPlan, _ := NewDepthPlan(record.ModelIdentity{Resolved: "qwen3"}, "dev1", []int{2048}, SealedContentDescriptor{Kind: "synthetic"}, 0)
	synthRep := AnalyzeDepth(synthPlan, []DepthStepObservation{measured[0]})
	if st, _ := synthRep.SatisfiesColdPrefillRequirement(2048, 60, true); st != "unresolved" {
		t.Fatalf("synthetic plan satisfied real-content requirement: %q", st)
	}
}
