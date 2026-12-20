package decision

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestColdPrefillRejectsMissingOrAmbiguousEvidence(t *testing.T) {
	zero := 0
	req := ColdPrefillAtRequirement{TargetTokens: 2048, MaxSeconds: 10}
	step := ColdPrefillStep{TargetTokens: 2048, PromptTokens: 2048, Outcome: "measured",
		CacheKnown: true, CachedTokens: &zero, PrefillSeconds: 5}
	check := func(kind string, steps ...ColdPrefillStep) {
		t.Helper()
		got := EvaluateColdPrefillRequirement("cold", req, &ColdPrefillEvidence{ContentKind: kind, Steps: steps})
		if got.State != RequirementUnresolved || got.Observed != nil || got.NextAction == nil {
			t.Errorf("content %q steps %+v got %+v", kind, steps, got)
		}
	}
	check("", step)
	check("unknown", step)
	slow := step
	slow.PrefillSeconds = 12
	check("real", step, slow)
	check("real", slow, step)
	for _, seconds := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		step.PrefillSeconds = seconds
		check("real", step)
	}
}

func TestColdPrefillAtRequirementThreeRowFixtureAndUnderTarget(t *testing.T) {
	req := ColdPrefillAtRequirement{TargetTokens: 245760, MaxSeconds: 1800, Content: "real"}
	if err := req.validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	zero := 0
	proj := 5400.0

	// Row 1: measured cold <= limit -> established.
	est := EvaluateColdPrefillRequirement("cold_240k", req, &ColdPrefillEvidence{
		ContentKind: "real",
		Steps: []ColdPrefillStep{{
			TargetTokens: 245760, Outcome: "measured", PromptTokens: 245760,
			PrefillSeconds: 950, CacheKnown: true, CachedTokens: &zero,
		}},
	})
	if est.State != RequirementEstablished || est.Observed == nil || *est.Observed != 950 {
		t.Fatalf("measured <= limit = %+v, want established", est)
	}

	// Row 2: measured cold > limit -> disproven.
	over := EvaluateColdPrefillRequirement("cold_240k", req, &ColdPrefillEvidence{
		ContentKind: "real",
		Steps: []ColdPrefillStep{{
			TargetTokens: 245760, Outcome: "measured", PromptTokens: 245760,
			PrefillSeconds: 2200, CacheKnown: true, CachedTokens: &zero,
		}},
	})
	if over.State != RequirementDisproven || over.Observed == nil || *over.Observed != 2200 {
		t.Fatalf("measured > limit = %+v, want disproven", over)
	}

	// Row 3: skipped_projected_over_limit -> unresolved with projected estimate and reason.
	skipped := EvaluateColdPrefillRequirement("cold_240k", req, &ColdPrefillEvidence{
		ContentKind: "real",
		Steps: []ColdPrefillStep{{
			TargetTokens: 245760, Outcome: "skipped_projected_over_limit",
			ProjectedPrefillSeconds: &proj, Reason: "budget stop at 1800s",
		}},
	})
	if skipped.State != RequirementUnresolved || !strings.Contains(skipped.Reason, "5400") || !strings.Contains(skipped.Reason, "budget stop") {
		t.Fatalf("skipped_projected_over_limit = %+v, want unresolved naming projected estimate and reason", skipped)
	}
}

func TestColdPrefillAtRequirementUnderTargetSyntheticAndNil(t *testing.T) {
	req := ColdPrefillAtRequirement{TargetTokens: 245760, MaxSeconds: 1800, Content: "real"}
	zero := 0

	// Under-target prompt tokens stay unresolved and name actual prompt tokens.
	under := EvaluateColdPrefillRequirement("cold_240k", req, &ColdPrefillEvidence{
		ContentKind: "real",
		Steps: []ColdPrefillStep{{
			TargetTokens: 245760, Outcome: "measured", PromptTokens: 190000,
			PrefillSeconds: 500, CacheKnown: true, CachedTokens: &zero,
		}},
	})
	if under.State != RequirementUnresolved || !strings.Contains(under.Reason, "190000") {
		t.Fatalf("under-target prompt = %+v, want unresolved reporting 190000", under)
	}

	// Synthetic content cannot satisfy content=real.
	synth := EvaluateColdPrefillRequirement("cold_240k", req, &ColdPrefillEvidence{
		ContentKind: "synthetic",
		Steps: []ColdPrefillStep{{
			TargetTokens: 245760, Outcome: "measured", PromptTokens: 245760,
			PrefillSeconds: 400, CacheKnown: true, CachedTokens: &zero,
		}},
	})
	if synth.State != RequirementUnresolved {
		t.Fatalf("synthetic content = %+v, want unresolved", synth)
	}

	// Nil evidence stays unresolved.
	missing := EvaluateColdPrefillRequirement("cold_240k", req, nil)
	if missing.State != RequirementUnresolved || missing.NextAction == nil {
		t.Fatalf("nil evidence = %+v, want unresolved with next action", missing)
	}
}

func TestLoadSpecAcceptsColdPrefillRequirementAndPreservesExistingSpecs(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "depth-spec.json")
	raw := `{
  "schema": "fitr.decision.spec.v1",
  "name": "long-context-coding",
  "evidence_level": "decide",
  "requirements": [
    {
      "id": "cold_240k",
      "cold_prefill_seconds_at": {
        "target_tokens": 245760,
        "max_seconds": 1800,
        "content": "real"
      }
    }
  ]
}`
	if err := os.WriteFile(specPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	spec, err := LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	if len(spec.Requirements) != 1 || spec.Requirements[0].ColdPrefillSecondsAt == nil {
		t.Fatalf("unexpected spec: %+v", spec)
	}
	// Invalid spec validation: non-positive target, invalid content kind.
	bad := spec
	bad.Requirements = []Requirement{{ID: "bad", ColdPrefillSecondsAt: &ColdPrefillAtRequirement{TargetTokens: 0, MaxSeconds: 10}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected rejection of target_tokens=0")
	}
	bad.Requirements = []Requirement{{ID: "bad2", ColdPrefillSecondsAt: &ColdPrefillAtRequirement{TargetTokens: 2048, MaxSeconds: 10, Content: "bogus"}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected rejection of unknown content kind")
	}
}

func TestColdPrefillThresholdPrecision(t *testing.T) {
	zero := 0
	for _, tc := range []struct {
		seconds, limit float64
		state          RequirementState
		comparison     string
	}{
		{2.1571219999999998, 2.156, RequirementDisproven, "2.157122s (> 2.156s)"},
		{2.1571219999999998, 2.158, RequirementEstablished, "2.157122s (<= 2.158s)"},
		{0.0007, 0.0007, RequirementEstablished, "0.0007s (<= 0.0007s)"},
		{math.Nextafter(1, 2), 1, RequirementDisproven, "1.0000000000000002s (> 1s)"},
	} {
		step := ColdPrefillStep{TargetTokens: 1024, PromptTokens: 1024, Outcome: "measured", CacheKnown: true, CachedTokens: &zero, PrefillSeconds: tc.seconds}
		got := EvaluateColdPrefillRequirement("cold", ColdPrefillAtRequirement{TargetTokens: 1024, MaxSeconds: tc.limit}, &ColdPrefillEvidence{ContentKind: "real", Steps: []ColdPrefillStep{step}})
		if got.State != tc.state || got.Observed == nil || *got.Observed != tc.seconds || !strings.Contains(got.Reason, tc.comparison) {
			t.Errorf("want %s %q, got %+v", tc.state, tc.comparison, got)
		}
	}
}
