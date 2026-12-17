package experiment

import (
	"math"
	"slices"
	"testing"

	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/record"
)

func TestConfirmationLegacyOrder(t *testing.T) {
	first := sealedExperimentRecord(t, 8192, nil, "2026-08-31T10:00:00Z", quantDigestA, "Q8_0", 18)
	second := sealedExperimentRecord(t, 8192, nil, "2026-08-31T11:00:00Z", quantDigestB, "Q4_K_M", 24)
	spec := quantDecisionSpec()
	spec.Evidence = decision.EvidenceConfirm
	plan, err := NewConfirmationPlan([]record.ModelIdentity{first.Manifest.Model, second.Manifest.Model}, "fixture-device-key", spec, 8192, 3)
	if err != nil {
		t.Fatal(err)
	}
	plan.SeedSet = "confirm-00000000000000000000000000000001"
	plan.Schema = "fitr.experiment.confirmation.plan.v1"
	plan.BlockOrder = nil
	plan.InterleavedOrder = []string{"model", "model", "model", "model", "model", "model"}
	// Frozen on 5223f02, before adding block_order to the wire format.
	for _, scheduled := range []bool{true, false} {
		if !scheduled {
			plan.InterleavedOrder = nil
		}
		plan.PlanSHA256 = "sha256:6b29c786e8c99451720d374692cc5c27c48586dd180916b37af92df5cb56ae1d"
		if !scheduled {
			plan.PlanSHA256 = "sha256:3928bb6913a7a176c2198d240f9a650fe2eabe869294f34271a913760fd5c2b7"
		}
		if err := plan.Validate(spec); err != nil {
			t.Fatal(err)
		}
		if ConfirmationPlanBinding(plan, 2).PointIndex != 2 {
			t.Fatal("legacy order changed")
		}
	}
	plan.InterleavedOrder = []string{"bogus"}
	plan.PlanSHA256, _ = confirmationPlanDigest(plan)
	if plan.Validate(spec) == nil {
		t.Fatal("invalid historical proposal accepted")
	}
}

func TestConfirmationOrderReplay(t *testing.T) {
	first := sealedExperimentRecord(t, 8192, nil, "2026-08-31T10:00:00Z", quantDigestA, "Q8_0", 18)
	second := sealedExperimentRecord(t, 8192, nil, "2026-08-31T11:00:00Z", quantDigestB, "Q4_K_M", 24)
	spec := quantDecisionSpec()
	spec.Evidence = decision.EvidenceConfirm
	ids := []record.ModelIdentity{first.Manifest.Model, second.Manifest.Model}
	plan, err := NewConfirmationPlan(ids, "fixture", spec, 8192, 3)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Schema != "fitr.experiment.confirmation.plan.v2" || plan.InterleavedOrder != nil {
		t.Fatal("new plan advertises v1 proposal")
	}
	for slot, candidate := range plan.BlockOrder {
		if binding := ConfirmationPlanBinding(plan, candidate); binding.PointIndex != slot+1 || binding.PointCount != 2 {
			t.Fatal(binding)
		}
	}
	for _, change := range []string{"missing", "reversed", "duplicate", "out-of-range", "seed", "proposal", "mixed"} {
		t.Run(change, func(t *testing.T) {
			bad := plan
			bad.BlockOrder = slices.Clone(plan.BlockOrder)
			switch change {
			case "missing":
				bad.BlockOrder = nil
			case "reversed":
				slices.Reverse(bad.BlockOrder)
			case "duplicate":
				bad.BlockOrder = []int{1, 1}
			case "out-of-range":
				bad.BlockOrder = []int{2, 3}
			case "seed":
				bad.SeedSet = "confirm-invalid-seed"
			case "proposal":
				bad.InterleavedOrder = []string{"other"}
			case "mixed":
				bad.Schema = legacyConfirmationSchema
			}
			bad.PlanSHA256, err = confirmationPlanDigest(bad)
			if err != nil {
				t.Fatal(err)
			}
			if err := bad.Validate(spec); err == nil {
				t.Fatal("accepted an invalid order with a recomputed digest")
			}
		})
	}
	if _, err := NewConfirmationPlan(ids, "fixture", spec, 8192, math.MaxInt); err == nil {
		t.Fatal("unbounded repeat count")
	}
}

func TestConfirmationOrderFixedSeed(t *testing.T) {
	for count := 2; count <= 4; count++ {
		order, err := confirmationBlockOrder(count, make([]byte, 16))
		if err != nil {
			t.Fatal(err)
		}
		want := append([]int{2, 3, 4}[:count-1:count-1], 1)
		if !slices.Equal(order, want) {
			t.Fatalf("fixed seed with %d candidates produced %v, want %v", count, order, want)
		}
	}
}
