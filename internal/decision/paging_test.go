package decision

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
)

func TestEvaluateCapacityRejectsPagedUnlessExplicitlyAllowed(t *testing.T) {
	est := int64(10 * device.GB)
	report := analysis.Report{
		Capacity: analysis.Capacity{
			Paged:        true,
			PagingReason: "read_bytes_delta=40GB majflt_delta=5000",
			Resident: &analysis.ResidentObservation{
				Estimate:         &est,
				RequestedContext: 32768,
				Status:           analysis.StatusAvailable,
				Supports:         []analysis.SupportClaim{analysis.ClaimExactContextResidentBytes},
			},
		},
	}

	req := CapacityRequirement{MaximumResidentBytes: 16 * device.GB, RequestedContext: 32768}
	got := evaluateCapacity(report, "memory", req)
	if got.State != RequirementDisproven || !strings.Contains(strings.ToLower(got.Reason), "paging") {
		t.Fatalf("paged result without allow_paged = %+v, want disproven naming paging", got)
	}

	req.AllowPaged = true
	allowed := evaluateCapacity(report, "memory", req)
	if allowed.State != RequirementEstablished {
		t.Fatalf("paged result with allow_paged = %+v, want established", allowed)
	}
}

func TestCapacityPressureCannotTransferAcrossAllocationWindows(t *testing.T) {
	for _, pair := range [][2]int{{8192, 32768}, {32768, 8192}} {
		measured, required := pair[0], pair[1]
		for _, kind := range []string{"clean", "paged", "pressure"} {
			report := analysis.Report{Context: analysis.Context{Requested: required}, Capacity: analysis.Capacity{
				Paged: kind == "paged", PressureFailure: kind == "pressure", Resident: &analysis.ResidentObservation{
					Estimate: new(int64(device.GB)), RequestedContext: measured, EffectiveContext: &measured,
					Status: analysis.StatusAvailable, Supports: []analysis.SupportClaim{analysis.ClaimExactContextResidentBytes},
				},
			}}
			req := CapacityRequirement{RequestedContext: required, MaximumResidentBytes: 2 * device.GB, AllowPaged: kind == "pressure"}
			mismatch := evaluateCapacity(report, "memory", req)
			if mismatch.State != RequirementUnresolved || mismatch.Observed != nil || mismatch.NextAction == nil {
				t.Errorf("measured %d wanted %d, %s: %+v", measured, required, kind, mismatch)
			}
			req.RequestedContext = measured
			match := evaluateCapacity(report, "memory", req)
			want := RequirementDisproven
			if kind == "clean" {
				want = RequirementEstablished
			}
			if match.State != want {
				t.Errorf("same allocation window %d, %s: %+v", measured, kind, match)
			}
		}
	}
}

func TestMeasurementActionCommands(t *testing.T) {
	for _, a := range []*Action{performanceAction(MetricDecodeTPS), capacityAction(0), capacityAction(32768)} {
		if strings.Join(a.Argv, " ") != "fitr run "+currentModelPlaceholder {
			t.Errorf("invalid run command: %+v", a)
		}
	}
	a := capacityAction(8192)
	if strings.Join(a.Argv, " ") != "fitr experiment context --help" || !strings.Contains(a.Reason, "8192") {
		t.Errorf("non-default context needs point-specific allocation: %+v", a)
	}
}
