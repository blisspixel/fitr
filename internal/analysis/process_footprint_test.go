package analysis

import (
	"encoding/json"
	"strings"
	"testing"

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
