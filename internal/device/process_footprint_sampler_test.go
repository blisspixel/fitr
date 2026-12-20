package device

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestProcessFootprintSamplerPeaksDeltasAndContention(t *testing.T) {
	var step atomic.Int32
	sources := FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) {
			n := uint64(step.Add(1))
			return ProcStatusRSS{
				RSSAnonBytes:  n * (1 << 30),
				RSSShmemBytes: 512 << 20,
				RSSFileBytes:  40 << 30, // excluded from footprint
			}, nil
		},
		ReadMemInfo: func() (uint64, uint64, bool) {
			if step.Load() >= 2 {
				return 12 << 30, 0, true
			}
			return 180 << 30, 0, true
		},
		ReadVMStat: func() (uint64, uint64, bool) {
			return 10, 0, true
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			if step.Load() == 0 {
				return "card0", 1 << 30, true
			}
			return "card0", 101 << 30, true
		},
		OtherRenderHolders: func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) {
			return false, true
		},
		ReadProcessIdentity: func() (string, bool) {
			return "pid:4242:start:1001", true
		},
	}

	sampler := NewProcessFootprintSampler(50*time.Millisecond, sources)
	sampler.CaptureBaseline()
	sampler.Start(context.Background())
	time.Sleep(80 * time.Millisecond)
	rec := sampler.Stop()

	if rec.Samples < 2 {
		t.Fatalf("samples = %d, want >= 2", rec.Samples)
	}
	if !rec.FitCleanly || rec.Contaminated {
		t.Fatalf("expected clean uncontaminated receipt: %+v", rec)
	}
	if rec.AcceleratorPool.GTTUsedBaselineBytes != 1<<30 || rec.AcceleratorPool.GTTUsedPeakBytes != 101<<30 {
		t.Fatalf("unexpected GTT range: %+v", rec.AcceleratorPool)
	}
	if rec.Host.RSSFilePeakBytes != 40<<30 {
		t.Fatalf("RSSFilePeakBytes = %d, want 40 GiB", rec.Host.RSSFilePeakBytes)
	}
	wantMin := uint64(100<<30) + rec.Host.RSSAnonPeakBytes + (512 << 20)
	if rec.FootprintBytes != wantMin {
		t.Fatalf("FootprintBytes = %d, want %d (must exclude RssFile)", rec.FootprintBytes, wantMin)
	}
	if !rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("expected clean verified receipt to satisfy exact_context_resident_bytes")
	}
}

func TestProcessFootprintSamplerFlagsSwapAndRenderContention(t *testing.T) {
	var tick int
	sources := FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) {
			return ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil
		},
		ReadMemInfo: func() (uint64, uint64, bool) {
			if tick == 0 {
				return 16 << 30, 0, true
			}
			return 1 << 30, 4 << 30, true
		},
		ReadVMStat: func() (uint64, uint64, bool) {
			if tick == 0 {
				return 100, 0, true
			}
			return 125, 1, true
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			return "card0", 50 << 30, true
		},
		OtherRenderHolders: func() ([]int, bool) {
			if tick > 0 {
				return []int{4242}, true
			}
			return nil, true
		},
	}

	sampler := NewProcessFootprintSampler(50*time.Millisecond, sources)
	sampler.CaptureBaseline()
	tick = 1
	sampler.SampleOnce()
	rec := sampler.Stop()

	if !rec.Contaminated || rec.FitCleanly {
		t.Fatalf("expected contaminated + failed fit receipt: %+v", rec)
	}
	if rec.System.SwapUsedDeltaBytes != 4<<30 || rec.System.PswpoutDelta != 25 || rec.System.OOMKillDelta != 1 {
		t.Fatalf("unexpected system deltas: %+v", rec.System)
	}
	if rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("contaminated/swapped receipt must never satisfy exact_context_resident_bytes")
	}
}

func TestDefaultLinuxFootprintSourcesReadsBoundedFixtures(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	sysDRM := filepath.Join(root, "drm")
	if err := os.MkdirAll(filepath.Join(procRoot, "1234"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sysDRM, "card0", "device"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(filepath.Join(procRoot, "1234", "status"), "RssAnon:\t1048576 kB\nRssShmem:\t0 kB\nRssFile:\t2097152 kB\n")
	writeFixture(filepath.Join(procRoot, "meminfo"), "MemTotal: 196608000 kB\nMemAvailable: 10000000 kB\nSwapTotal: 8388608 kB\nSwapFree: 8388608 kB\n")
	writeFixture(filepath.Join(procRoot, "vmstat"), "pswpout 0\noom_kill 0\n")
	writeFixture(filepath.Join(sysDRM, "card0", "device", "mem_info_gtt_used"), "1073741824\n")

	sampler := NewProcessFootprintSampler(50*time.Millisecond, DefaultLinuxFootprintSources(procRoot, sysDRM, 1234))
	sampler.CaptureBaseline()
	writeFixture(filepath.Join(sysDRM, "card0", "device", "mem_info_gtt_used"), "2147483648\n")
	rec := sampler.Stop()
	if rec.FootprintBytes != 2<<30 {
		t.Fatalf("FootprintBytes = %d, want 2 GiB (1 GiB GTT delta + 1 GiB RssAnon)", rec.FootprintBytes)
	}
	if rec.Host.RSSFilePeakBytes != 2<<30 {
		t.Fatalf("RSSFilePeakBytes = %d, want 2 GiB", rec.Host.RSSFilePeakBytes)
	}
	// DefaultLinuxFootprintSources does not fabricate external drift assessment.
	if rec.AcceleratorPool.ExternalDriftAssessed || rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("unassessed default linux sources must not claim exact context fit: %+v", rec)
	}
}

func TestParseProcMemInfoCountersRequiresSwapKeys(t *testing.T) {
	if _, _, ok := ParseProcMemInfoCounters([]byte("MemAvailable: 10000 kB\n")); ok {
		t.Fatal("ParseProcMemInfoCounters must not return ok=true when SwapTotal/SwapFree are absent")
	}
	avail, swapUsed, ok := ParseProcMemInfoCounters([]byte("MemAvailable: 10000 kB\nSwapTotal: 4096 kB\nSwapFree: 3072 kB\n"))
	if !ok || avail != 10000*1024 || swapUsed != 1024*1024 {
		t.Fatalf("ParseProcMemInfoCounters = (%d, %d, %v), want (10240000, 1048576, true)", avail, swapUsed, ok)
	}
}

func TestSamplerPostBaselineGTTDoesNotInferZeroBaseline(t *testing.T) {
	tick := 0
	sampler := NewProcessFootprintSampler(50*time.Millisecond, FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) { return ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
		ReadGTTUsed: func() (string, uint64, bool) {
			if tick == 0 {
				return "", 0, false
			}
			return "card0", 100 << 30, true
		},
		ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
		ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, true },
		OtherRenderHolders:  func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) { return false, true },
	})
	sampler.CaptureBaseline()
	tick = 1
	sampler.SampleOnce()
	rec := sampler.Stop()
	if !rec.AcceleratorPool.AppearedPostBaseline || rec.AcceleratorPool.BaselineObserved {
		t.Fatalf("expected post-baseline appearance with BaselineObserved=false, got %+v", rec.AcceleratorPool)
	}
	// Must not fabricate gttBaseline=0 -> gttDelta=100 GiB.
	if rec.FootprintBytes != 2<<30 {
		t.Fatalf("FootprintBytes = %d, want 2 GiB host-only diagnostic (not fabricated 102 GiB)", rec.FootprintBytes)
	}
	if rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("post-baseline GTT appearance must not satisfy exact context claim: %+v", rec)
	}
}

func TestSamplerAdapterChangeMidRunBlocksClaim(t *testing.T) {
	tick := 0
	sampler := NewProcessFootprintSampler(50*time.Millisecond, FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) { return ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
		ReadGTTUsed: func() (string, uint64, bool) {
			if tick == 0 {
				return "card0", 1 << 30, true
			}
			return "card1", 80 << 30, true
		},
		ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
		ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, true },
		OtherRenderHolders:  func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) { return false, true },
	})
	sampler.CaptureBaseline()
	tick = 1
	sampler.SampleOnce()
	rec := sampler.Stop()
	if !rec.AcceleratorPool.AdapterChanged || len(rec.AcceleratorPool.ObservedAdapters) != 2 {
		t.Fatalf("expected adapter change with 2 observed adapters, got %+v", rec.AcceleratorPool)
	}
	if rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("adapter change must block exact context claim: %+v", rec)
	}
}

func TestSamplerProcessIdentityChangeMidRunBlocksClaim(t *testing.T) {
	tick := 0
	sampler := NewProcessFootprintSampler(50*time.Millisecond, FootprintSampleSources{
		ReadStatus:          func() (ProcStatusRSS, error) { return ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
		ReadGTTUsed:         func() (string, uint64, bool) { return "card0", 50 << 30, true },
		ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
		ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, true },
		OtherRenderHolders:  func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) { return false, true },
		ReadProcessIdentity: func() (string, bool) {
			if tick == 0 {
				return "pid:100:start:10", true
			}
			return "pid:100:start:99", true
		},
	})
	sampler.CaptureBaseline()
	tick = 1
	sampler.SampleOnce()
	rec := sampler.Stop()
	if !rec.ProcessIdentityChanged || rec.CanSatisfyExactContextResidentClaim(true) {
		t.Fatalf("process identity change must block claim: %+v", rec)
	}
}
