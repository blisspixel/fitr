package experiment

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
)

func TestSamplerConditionPlanRouteCapabilityMissingFieldsAndDivergence(t *testing.T) {
	f64 := func(v float64) *float64 { return &v }
	iPtr := func(v int) *int { return &v }
	model := record.ModelIdentity{Resolved: "qwen3:8b"}

	// Generic openai-compatible route cannot send top_k / min_p / repeat_penalty;
	// absent repeat_penalty stays absent and not_sent (never silently turned on).
	plan, err := NewSamplerConditionPlan(model, "openai-compatible", SamplerConditionSpec{
		Origin:      "artifact-declared",
		Temperature: f64(0.6),
		TopK:        iPtr(20),
		Seed:        iPtr(42),
	})
	if err != nil {
		t.Fatalf("NewSamplerConditionPlan: %v", err)
	}
	if plan.BoardAllowed {
		t.Fatal("sampler condition must never be allowed on the Board")
	}
	statusByName := map[string]SamplerFieldStatus{}
	for _, f := range plan.FieldStatus {
		statusByName[f.Name] = f
	}
	if statusByName["temperature"].Sent != "sent" || statusByName["seed"].Sent != "sent" {
		t.Fatalf("expected temperature and seed sent: %+v", statusByName)
	}
	if statusByName["top_k"].Sent != "not_sent" || !strings.Contains(statusByName["top_k"].Reason, "openai-compatible") {
		t.Fatalf("expected top_k not_sent naming openai-compatible: %+v", statusByName["top_k"])
	}
	if statusByName["repeat_penalty"].Source != "absent" || statusByName["repeat_penalty"].Sent != "not_sent" {
		t.Fatalf("repeat_penalty must never be silently enabled: %+v", statusByName["repeat_penalty"])
	}

	// Compare greedy vs condition when a need passes in one and fails in the other,
	// and when the runtime does not honour the declared seed.
	honoured := false
	rep := CompareSamplerCondition(plan,
		map[string]string{"reasoning": "FAIL", "structured_output": "PASS"},
		map[string]string{"reasoning": "PASS", "structured_output": "PASS"},
		&honoured,
	)
	if rep.PooledWithGreedy || rep.EligibleForBoard {
		t.Fatalf("must never pool with greedy or enter Board: %+v", rep)
	}
	if !strings.Contains(rep.SeedNote, "did not honour") {
		t.Fatalf("expected seed non-honour note, got %q", rep.SeedNote)
	}
	if len(rep.Needs) != 2 || !rep.Needs[0].Diverged || rep.Needs[1].Diverged {
		t.Fatalf("expected reasoning diverged and structured_output matched: %+v", rep.Needs)
	}
}
