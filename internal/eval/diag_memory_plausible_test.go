package eval

import (
	"context"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

type allocationBackend struct {
	fakeBackend
	tag, resident, accelerator int64
}

func (b *allocationBackend) Tags(context.Context) ([]ollama.ModelInfo, error) {
	return []ollama.ModelInfo{{Name: "candidate", Size: b.tag}}, nil
}

func (b *allocationBackend) PS(context.Context) ([]ollama.RunningModel, error) {
	return []ollama.RunningModel{{Name: "candidate", Size: b.resident, SizeVRAM: b.accelerator, ContextLength: 4096}}, nil
}

// Ollama 0.35.0 reported 0.41 GB for a 6.13 GiB artifact with no offload. The
// value cannot be that allocation, so it must not reach the resident gate.
func TestRunMemoryRejectsCPUAllocationSmallerThanItsArtifact(t *testing.T) {
	const mib = int64(1 << 20)
	for _, tc := range []struct {
		name                       string
		tag, resident, accelerator int64
		want                       Outcome
	}{
		{"CPU below artifact", 6277 * mib, 420 * mib, 0, OutcomeSkipped},
		{"CPU at artifact", 3000 * mib, 3000 * mib, 0, OutcomePass},
		{"CPU above artifact", 3000 * mib, 3700 * mib, 0, OutcomePass},
		{"artifact size unknown", 0, 420 * mib, 0, OutcomePass},
		{"partial offload unchanged", 6277 * mib, 420 * mib, 200 * mib, OutcomePass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result, err := RunMemory(t.Context(), &allocationBackend{tag: tc.tag, resident: tc.resident, accelerator: tc.accelerator}, "candidate", 4096)
			if err != nil {
				t.Fatal(err)
			}
			if result.Outcome != tc.want {
				t.Fatalf("outcome = %s (%+v), want %s", result.Outcome, result, tc.want)
			}
			if err := result.ValidateReceipt(); err != nil {
				t.Fatal(err)
			}
			if tc.want != OutcomeSkipped {
				return
			}
			if _, ok := result.VerifiedAt(4096); ok || !strings.Contains(result.UnavailableReason, "440401920") ||
				!strings.Contains(result.UnavailableReason, "6581911552") {
				t.Fatalf("contradictory allocation kept a claim or lost its byte counts: %+v", result)
			}
		})
	}
}
