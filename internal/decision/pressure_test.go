package decision

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/analysis"
)

func TestObservedOOMDisprovesCapacityEvenWithPagingAllowed(t *testing.T) {
	report := analysis.Report{Capacity: analysis.Capacity{PagingReason: "oom_kill_delta=1", PressureFailure: true}}
	got := evaluateCapacity(report, "memory", CapacityRequirement{AllowPaged: true})
	if got.State != RequirementDisproven || !strings.Contains(got.Reason, "oom_kill_delta=1") {
		t.Fatalf("lost observed OOM: %+v", got)
	}
}
