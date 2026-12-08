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
