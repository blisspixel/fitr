package analysis

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
)

func TestCapacityFromProcessFootprintSatisfiesClaimWhenCleanAndVerified(t *testing.T) {
	ctxVal := 65536
	fp := device.BuildProcessFootprintReceipt(
		"card0", 500, 12,
		device.PeakHostCounters{RSSAnonPeakBytes: 2 << 30, RSSFilePeakBytes: 40 << 30},
		1<<30, 101<<30,
		device.SystemFootprint{MemAvailableMinBytes: 10 << 30},
		nil, false,
	)
	rec := &record.Record{
		TaskPlan: record.TaskPlan{Memory: true},
		Memory: eval.MemoryResult{
			RequestedCtx: 65536,
			EffectiveCtx: &ctxVal,
		},
		ProcessFootprint: &fp,
	}
	capOut := capacityFrom(rec, false)
	if capOut.Resident == nil {
		t.Fatal("expected Resident observation from clean process footprint")
	}
	if capOut.Resident.Acquisition != AcquisitionProcessFootprint {
		t.Fatalf("Acquisition = %q, want %q", capOut.Resident.Acquisition, AcquisitionProcessFootprint)
	}
	if capOut.Resident.Status != StatusAvailable {
		t.Fatalf("Status = %q, want %q", capOut.Resident.Status, StatusAvailable)
	}
	if *capOut.Resident.Estimate != int64(102<<30) {
		t.Fatalf("Estimate = %d, want 102 GiB", *capOut.Resident.Estimate)
	}
	if len(capOut.Resident.Supports) != 1 || capOut.Resident.Supports[0] != ClaimExactContextResidentBytes {
		t.Fatalf("Supports = %v, want [%s]", capOut.Resident.Supports, ClaimExactContextResidentBytes)
	}
}

func TestCapacityFromProcessFootprintFailsClosedOnContaminationSwapOrUnverifiedCtx(t *testing.T) {
	verifiedCtx := 65536
	wrongCtx := 32768
	cases := []struct {
		name string
		ctx  *int
		fp   device.ProcessFootprintReceipt
	}{
		{
			name: "contaminated render node",
			ctx:  &verifiedCtx,
			fp: device.BuildProcessFootprintReceipt(
				"card0", 500, 4,
				device.PeakHostCounters{RSSAnonPeakBytes: 2 << 30},
				1<<30, 50<<30,
				device.SystemFootprint{MemAvailableMinBytes: 10 << 30},
				[]int{999}, false,
			),
		},
		{
			name: "swap out delta",
			ctx:  &verifiedCtx,
			fp: device.BuildProcessFootprintReceipt(
				"card0", 500, 4,
				device.PeakHostCounters{RSSAnonPeakBytes: 2 << 30},
				1<<30, 50<<30,
				device.SystemFootprint{MemAvailableMinBytes: 1 << 30, PswpoutDelta: 12},
				nil, false,
			),
		},
		{
			name: "unverified effective context",
			ctx:  &wrongCtx,
			fp: device.BuildProcessFootprintReceipt(
				"card0", 500, 4,
				device.PeakHostCounters{RSSAnonPeakBytes: 2 << 30},
				1<<30, 50<<30,
				device.SystemFootprint{MemAvailableMinBytes: 10 << 30},
				nil, false,
			),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &record.Record{
				TaskPlan:         record.TaskPlan{Memory: true},
				Memory:           eval.MemoryResult{RequestedCtx: 65536, EffectiveCtx: tc.ctx},
				ProcessFootprint: &tc.fp,
			}
			capOut := capacityFrom(rec, false)
			if capOut.Resident == nil {
				t.Fatal("expected descriptive Resident observation")
			}
			if capOut.Resident.Status != StatusDescriptiveOnly {
				t.Fatalf("Status = %q, want %q", capOut.Resident.Status, StatusDescriptiveOnly)
			}
			if len(capOut.Resident.Supports) != 0 {
				t.Fatalf("Supports = %v, want empty (fail closed)", capOut.Resident.Supports)
			}
		})
	}
}

func TestRecordOmitsProcessFootprintWhenNil(t *testing.T) {
	b, err := json.Marshal(record.Record{Model: "qwen3:8b"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "process_footprint") {
		t.Fatalf("nil ProcessFootprint must be omitted from JSON: %s", string(b))
	}
}

func TestSamplerToAnalysisRSSOnlyWithMissingGTTAndPressure(t *testing.T) {
	verifiedCtx := 65536
	sampler := device.NewProcessFootprintSampler(50*time.Millisecond, device.FootprintSampleSources{
		ReadStatus: func() (device.ProcStatusRSS, error) {
			return device.ProcStatusRSS{RSSAnonBytes: 2 << 30, RSSFileBytes: 10 << 30}, nil
		},
		ReadGTTUsed:        func() (string, uint64, bool) { return "", 0, false },
		ReadMemInfo:        func() (uint64, uint64, bool) { return 0, 0, false },
		ReadVMStat:         func() (uint64, uint64, bool) { return 0, 0, false },
		OtherRenderHolders: func() ([]int, bool) { return nil, true },
	})
	sampler.CaptureBaseline()
	sampler.SampleOnce()
	fp := sampler.Stop()
	if fp.CapacityFailureReason != "" {
		t.Fatalf("missing counters must not fabricate a capacity failure: %q", fp.CapacityFailureReason)
	}
	rec := &record.Record{
		TaskPlan:         record.TaskPlan{Memory: true},
		Memory:           eval.MemoryResult{RequestedCtx: verifiedCtx, EffectiveCtx: &verifiedCtx},
		ProcessFootprint: &fp,
	}
	capOut := capacityFrom(rec, false)
	if capOut.Resident == nil || capOut.Resident.Estimate == nil || *capOut.Resident.Estimate != int64(2<<30) {
		t.Fatalf("expected readable host RSS diagnostic, got %+v", capOut.Resident)
	}
	if capOut.Resident.Status != StatusDescriptiveOnly || len(capOut.Resident.Supports) != 0 {
		t.Fatalf("missing GTT+pressure must stay unresolved (descriptive_only, no claims), got status=%q supports=%v",
			capOut.Resident.Status, capOut.Resident.Supports)
	}
}

func TestSamplerToAnalysisGTTOkWithMissingPressure(t *testing.T) {
	verifiedCtx := 65536
	var tick int
	sampler := device.NewProcessFootprintSampler(50*time.Millisecond, device.FootprintSampleSources{
		ReadStatus: func() (device.ProcStatusRSS, error) {
			return device.ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			if tick == 0 {
				return "card0", 1 << 30, true
			}
			return "card0", 51 << 30, true
		},
		ReadMemInfo:         func() (uint64, uint64, bool) { return 0, 0, false },
		ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, false },
		OtherRenderHolders:  func() ([]int, bool) { return nil, true },
		AssessExternalDrift: func() (bool, bool) { return false, true },
	})
	sampler.CaptureBaseline()
	tick = 1
	sampler.SampleOnce()
	fp := sampler.Stop()
	if fp.CapacityFailureReason != "" {
		t.Fatalf("unavailable pressure counters must not fabricate a capacity failure: %q", fp.CapacityFailureReason)
	}
	rec := &record.Record{
		TaskPlan:         record.TaskPlan{Memory: true},
		Memory:           eval.MemoryResult{RequestedCtx: verifiedCtx, EffectiveCtx: &verifiedCtx},
		ProcessFootprint: &fp,
	}
	capOut := capacityFrom(rec, false)
	if capOut.Resident == nil || capOut.Resident.Status != StatusDescriptiveOnly || len(capOut.Resident.Supports) != 0 {
		t.Fatalf("missing pressure counters must stay unresolved, got %+v", capOut.Resident)
	}
}

func TestSamplerToAnalysisPostBaselineAdapterAndDriftStayUnresolved(t *testing.T) {
	assertUnresolvedSamplerCase(t, "post-baseline GTT", func(tick *int) device.FootprintSampleSources {
		return device.FootprintSampleSources{
			ReadStatus: func() (device.ProcStatusRSS, error) { return device.ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
			ReadGTTUsed: func() (string, uint64, bool) {
				if *tick == 0 {
					return "", 0, false
				}
				return "card0", 40 << 30, true
			},
			ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
			ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, true },
			OtherRenderHolders:  func() ([]int, bool) { return nil, true },
			AssessExternalDrift: func() (bool, bool) { return false, true },
		}
	})
	assertUnresolvedSamplerCase(t, "adapter changed mid-run", func(tick *int) device.FootprintSampleSources {
		return device.FootprintSampleSources{
			ReadStatus: func() (device.ProcStatusRSS, error) { return device.ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
			ReadGTTUsed: func() (string, uint64, bool) {
				if *tick == 0 {
					return "card0", 1 << 30, true
				}
				return "card1", 40 << 30, true
			},
			ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
			ReadVMStat:          func() (uint64, uint64, bool) { return 0, 0, true },
			OtherRenderHolders:  func() ([]int, bool) { return nil, true },
			AssessExternalDrift: func() (bool, bool) { return false, true },
		}
	})
	assertUnresolvedSamplerCase(t, "external drift unassessed", func(tick *int) device.FootprintSampleSources {
		return device.FootprintSampleSources{
			ReadStatus: func() (device.ProcStatusRSS, error) { return device.ProcStatusRSS{RSSAnonBytes: 2 << 30}, nil },
			ReadGTTUsed: func() (string, uint64, bool) {
				if *tick == 0 {
					return "card0", 1 << 30, true
				}
				return "card0", 41 << 30, true
			},
			ReadMemInfo:        func() (uint64, uint64, bool) { return 20 << 30, 0, true },
			ReadVMStat:         func() (uint64, uint64, bool) { return 0, 0, true },
			OtherRenderHolders: func() ([]int, bool) { return nil, true },
		}
	})
}

func assertUnresolvedSamplerCase(t *testing.T, name string, build func(tick *int) device.FootprintSampleSources) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		verifiedCtx := 65536
		tick := 0
		sampler := device.NewProcessFootprintSampler(50*time.Millisecond, build(&tick))
		sampler.CaptureBaseline()
		tick = 1
		sampler.SampleOnce()
		fp := sampler.Stop()
		if fp.CapacityFailureReason != "" {
			t.Fatalf("unresolved observation must not set CapacityFailureReason: %q", fp.CapacityFailureReason)
		}
		rec := &record.Record{
			TaskPlan:         record.TaskPlan{Memory: true},
			Memory:           eval.MemoryResult{RequestedCtx: verifiedCtx, EffectiveCtx: &verifiedCtx},
			ProcessFootprint: &fp,
		}
		capOut := capacityFrom(rec, false)
		if capOut.Resident == nil || capOut.Resident.Status != StatusDescriptiveOnly || len(capOut.Resident.Supports) != 0 {
			t.Fatalf("%s must stay unresolved, got %+v", name, capOut.Resident)
		}
	})
}

func TestSamplerToAnalysisLegacyAndPositiveControl(t *testing.T) {
	verifiedCtx := 65536
	t.Run("historical incomplete receipt is not retroactively promoted", func(t *testing.T) {
		legacyJSON := `{"schema":"fitr.process-footprint.v1","pid_binding":"listener","sample_interval_ms":500,"samples":4,"host":{"rss_anon_peak_bytes":2147483648,"rss_shmem_peak_bytes":0,"rss_file_peak_bytes":0,"source":"/proc/PID/status"},"accelerator_pool":{"domain":"unified","adapter":"card0","gtt_used_baseline_bytes":0,"gtt_used_peak_bytes":0,"source":"drm sysfs mem_info_gtt_used","attribution":"adapter-wide"},"system":{"mem_available_min_bytes":0,"swap_used_delta_bytes":0,"pswpout_delta":0,"oom_kill_delta":0},"footprint_bytes":2147483648,"formula":"gtt_peak - gtt_baseline + rss_anon_peak + rss_shmem_peak","contaminated":false,"fit_cleanly":true}`
		var legacy device.ProcessFootprintReceipt
		if err := json.Unmarshal([]byte(legacyJSON), &legacy); err != nil {
			t.Fatal(err)
		}
		rec := &record.Record{
			TaskPlan:         record.TaskPlan{Memory: true},
			Memory:           eval.MemoryResult{RequestedCtx: verifiedCtx, EffectiveCtx: &verifiedCtx},
			ProcessFootprint: &legacy,
		}
		capOut := capacityFrom(rec, false)
		if capOut.Resident == nil || capOut.Resident.Status != StatusDescriptiveOnly || len(capOut.Resident.Supports) != 0 {
			t.Fatalf("incomplete legacy receipt was retroactively promoted: %+v", capOut.Resident)
		}
	})

	t.Run("positive control earns exact context resident claim", func(t *testing.T) {
		tick := 0
		sampler := device.NewProcessFootprintSampler(50*time.Millisecond, device.FootprintSampleSources{
			ReadStatus: func() (device.ProcStatusRSS, error) {
				return device.ProcStatusRSS{RSSAnonBytes: 2 << 30, RSSShmemBytes: 512 << 20, RSSFileBytes: 30 << 30}, nil
			},
			ReadGTTUsed: func() (string, uint64, bool) {
				if tick == 0 {
					return "card0", 1 << 30, true
				}
				return "card0", 51 << 30, true
			},
			ReadMemInfo:         func() (uint64, uint64, bool) { return 20 << 30, 0, true },
			ReadVMStat:          func() (uint64, uint64, bool) { return 5, 0, true },
			OtherRenderHolders:  func() ([]int, bool) { return nil, true },
			AssessExternalDrift: func() (bool, bool) { return false, true },
			ReadProcessIdentity: func() (string, bool) { return "pid:4242:start:777", true },
		})
		sampler.CaptureBaseline()
		tick = 1
		sampler.SampleOnce()
		fp := sampler.Stop()
		rec := &record.Record{
			TaskPlan:         record.TaskPlan{Memory: true},
			Memory:           eval.MemoryResult{RequestedCtx: verifiedCtx, EffectiveCtx: &verifiedCtx},
			ProcessFootprint: &fp,
		}
		capOut := capacityFrom(rec, false)
		if capOut.Resident == nil || capOut.Resident.Status != StatusAvailable {
			t.Fatalf("positive control status = %+v, want StatusAvailable", capOut.Resident)
		}
		wantBytes := int64((50 << 30) + (2 << 30) + (512 << 20))
		if *capOut.Resident.Estimate != wantBytes {
			t.Fatalf("positive control estimate = %d, want %d", *capOut.Resident.Estimate, wantBytes)
		}
		if len(capOut.Resident.Supports) != 1 || capOut.Resident.Supports[0] != ClaimExactContextResidentBytes {
			t.Fatalf("positive control supports = %v, want [%s]", capOut.Resident.Supports, ClaimExactContextResidentBytes)
		}
	})
}
