package device

import (
	"errors"
	"testing"
	"time"
)

func TestSamplerRefusesIncompleteOrDisjointEvidence(t *testing.T) {
	for _, scenario := range []string{"rss_gap", "adapter_gap", "meminfo_gap", "vmstat_gap", "identity_absent", "different_peaks", "below_baseline"} {
		t.Run(scenario, func(t *testing.T) {
			receipt := sampleScenario(scenario)
			if receipt.CanSatisfyExactContextResidentClaim(true) || receipt.FitCleanly || len(receipt.UnresolvedReasons) == 0 {
				t.Fatal("incomplete evidence credited as clean")
			}
			if receipt.CapacityFailureReason != "" {
				t.Fatal("missing observation cannot prove a capacity failure")
			}
		})
	}
}

func sampleScenario(scenario string) ProcessFootprintReceipt {
	tick := 0
	src := FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) {
			if tick == 2 && scenario == "rss_gap" {
				return ProcStatusRSS{}, errors.New("gone")
			}
			anon := uint64(4096)
			if tick == 1 && scenario == "different_peaks" {
				anon = 8192
			}
			return ProcStatusRSS{RSSAnonBytes: anon}, nil
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			if tick == 0 {
				return "card1", 4096, true
			}
			if tick == 2 && scenario == "below_baseline" {
				return "card1", 2048, true
			}
			return "card1", 4096 + uint64(tick)*4096, tick != 2 || scenario != "adapter_gap"
		},
		ReadMemInfo:         func() (uint64, uint64, bool) { return 100000, 0, tick != 2 || scenario != "meminfo_gap" },
		ReadVMStat:          func() (uint64, uint64, bool) { return 1, 0, tick != 2 || scenario != "vmstat_gap" },
		OtherRenderHolders:  func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) { return false, true },
		ReadProcessIdentity: func() (string, bool) { return "same", true },
	}
	if scenario == "identity_absent" {
		src.ReadProcessIdentity = nil
	}
	s := NewProcessFootprintSampler(500*time.Millisecond, src)
	s.CaptureBaseline()
	for tick = 1; tick <= 2; tick++ {
		s.SampleOnce()
	}
	return s.Stop()
}
