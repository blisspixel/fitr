package device

import (
	"math"
	"strings"
	"testing"
)

func TestCPUBusyShareExcludesIdleAndGuestDoubleCounting(t *testing.T) {
	before := "cpu  100 0 100 800 0 0 0 0 50 0\ncpu0 1 1 1 1\n"
	after := "cpu  300 0 100 1500 100 0 0 0 250 0\ncpu0 1 1 1 1\n"
	if got, ok := cpuBusyShare(before, after); !ok || math.Abs(got-0.2) > 1e-9 {
		t.Fatalf("busy share = %v (%v), want 0.2", got, ok)
	}
	for name, pair := range map[string][2]string{
		"unchanged": {before, before}, "backwards": {after, before}, "empty": {"", after},
		"short": {"cpu 1 2 3", after}, "malformed": {"cpu a 0 0 0 0 0 0 0", after},
	} {
		if _, ok := cpuBusyShare(pair[0], pair[1]); ok {
			t.Fatalf("%s counters produced a reading", name)
		}
	}
}

func TestCPUContentionNoteNeedsCPUPlacementAndRealLoad(t *testing.T) {
	note := CPUContentionNote("CPU", 4.2, 18)
	if !strings.Contains(note, "4.2 of 18") || !strings.Contains(note, "num_thread") {
		t.Fatalf("note = %q", note)
	}
	for _, quiet := range []string{CPUContentionNote("CPU", 0.9, 18), CPUContentionNote("GPU 100%", 9, 18),
		CPUContentionNote("unknown", 9, 18), CPUContentionNote("CPU", 0, 18)} {
		if quiet != "" {
			t.Fatalf("unexpected note %q", quiet)
		}
	}
}
