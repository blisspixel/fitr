package device

import "testing"

func TestFootprintRechecksUnderlyingObservations(t *testing.T) {
	base := BuildProcessFootprintReceipt("card0", 500, 10, PeakHostCounters{RSSAnonPeakBytes: 1024}, 100, 1000, SystemFootprint{}, nil, false)
	if !base.CanSatisfyExactContextResidentClaim(true) {
		t.Fatal("invalid control")
	}
	for name, change := range map[string]func(*ProcessFootprintReceipt){
		"swap":       func(r *ProcessFootprintReceipt) { r.System.PswpoutDelta = 2 },
		"oom":        func(r *ProcessFootprintReceipt) { r.System.OOMKillDelta = 1 },
		"swap_bytes": func(r *ProcessFootprintReceipt) { r.System.SwapUsedDeltaBytes = 1 },
		"total":      func(r *ProcessFootprintReceipt) { r.FootprintBytes++ },
		"formula":    func(r *ProcessFootprintReceipt) { r.Formula = "VmRSS" },
		"binding":    func(r *ProcessFootprintReceipt) { r.PIDBinding = "" },
		"samples":    func(r *ProcessFootprintReceipt) { r.AlignedSamples = r.Samples + 1 },
		"peak":       func(r *ProcessFootprintReceipt) { r.AcceleratorPool.GTTUsedPeakBytes = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			r := base
			change(&r)
			if r.CanSatisfyExactContextResidentClaim(true) {
				t.Fatal("inconsistent process receipt earned an exact claim")
			}
		})
	}
}
