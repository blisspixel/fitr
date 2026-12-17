package device

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildProcessFootprintExcludesRssFileAndDetectsContaminationAndSwap(t *testing.T) {
	procDir := t.TempDir()
	pidDir := filepath.Join(procDir, "4242")
	if err := os.MkdirAll(pidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	status := "Name:\tllama-server\nVmRSS:\t56800000 kB\nRssAnon:\t2000000 kB\nRssFile:\t54000000 kB\nRssShmem:\t100000 kB\n"
	if err := os.WriteFile(filepath.Join(pidDir, "status"), []byte(status), 0o600); err != nil {
		t.Fatal(err)
	}
	rss, err := ReadProcStatusRSS(procDir, 4242)
	if err != nil {
		t.Fatal(err)
	}
	if rss.RSSAnonBytes != 2000000*1024 || rss.RSSShmemBytes != 100000*1024 || rss.RSSFileBytes != 54000000*1024 {
		t.Fatalf("parsed rss = %+v", rss)
	}

	gttBase := uint64(512_000_000)
	gttPeak := uint64(183_013_883_904)
	clean := BuildProcessFootprintReceipt("0000:c5:00.0", 500, 100, PeakHostCounters{
		RSSAnonPeakBytes:  rss.RSSAnonBytes,
		RSSShmemPeakBytes: rss.RSSShmemBytes,
		RSSFilePeakBytes:  rss.RSSFileBytes,
	}, gttBase, gttPeak, SystemFootprint{MemAvailableMinBytes: 9_663_676_416}, nil, false)

	want := (gttPeak - gttBase) + rss.RSSAnonBytes + rss.RSSShmemBytes
	if clean.FootprintBytes != want || clean.Formula != ProcessFootprintFormula {
		t.Fatalf("footprint=%d want=%d formula=%q", clean.FootprintBytes, want, clean.Formula)
	}
	if !clean.CanSatisfyExactContextResidentClaim(true) || clean.CanSatisfyExactContextResidentClaim(false) {
		t.Fatalf("clean claim eligibility unexpected: verified=%v unverified=%v",
			clean.CanSatisfyExactContextResidentClaim(true), clean.CanSatisfyExactContextResidentClaim(false))
	}

	// Second render node holder contaminates the observation and blocks exact-context claim.
	contam := BuildProcessFootprintReceipt("0000:c5:00.0", 500, 100, PeakHostCounters{
		RSSAnonPeakBytes: rss.RSSAnonBytes,
	}, gttBase, gttPeak, SystemFootprint{}, []int{9999}, false)
	if !contam.Contaminated || contam.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("contaminated receipt must not satisfy exact-context claim: %+v", contam)
	}

	// Swap-out or OOM kill produces capacity failure reason, not clean fit.
	swapped := BuildProcessFootprintReceipt("0000:c5:00.0", 500, 100, PeakHostCounters{
		RSSAnonPeakBytes: rss.RSSAnonBytes,
	}, gttBase, gttPeak, SystemFootprint{PswpoutDelta: 2048, SwapUsedDeltaBytes: 8 << 30}, nil, false)
	if swapped.FitCleanly || !strings.Contains(swapped.CapacityFailureReason, "pswpout_delta") || swapped.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("swapped receipt should fail capacity cleanly: %+v", swapped)
	}
}

func TestUnresolvedListenerCannotReportCleanFit(t *testing.T) {
	obs := ProcessFootprintObservation{HostObserved: true, Samples: 2, AlignedSamples: 2, Adapter: "card1", GTTBaselinePhase: "in_run",
		GTTBaselineObserved: true, GTTPeakObserved: true, GTTBaseline: 100, GTTPeak: 110, OtherRenderHolders: []int{23},
		System: SystemFootprint{MemAvailableObserved: true, SwapDeltaObserved: true, PswpoutDeltaObserved: true, OOMKillDeltaObserved: true}}
	for i := 0; i < 2; i++ {
		r := BuildProcessFootprintReceiptObserved(obs)
		if r.FitCleanly || r.CapacityFailureReason != "" || r.CanSatisfyExactContextResidentClaim(true) || r.FootprintBytes != 10 {
			t.Errorf("case %d: clean=%t pressure=%q footprint=%d", i, r.FitCleanly, r.CapacityFailureReason, r.FootprintBytes)
		}
		obs.OtherRenderHolders = nil
	}
}
