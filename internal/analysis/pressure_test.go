package analysis

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/record"
)

func TestObservedOOMSurvivesMissingAllocation(t *testing.T) {
	r := &record.Record{ProcessFootprint: &device.ProcessFootprintReceipt{System: device.SystemFootprint{OOMKillDeltaObserved: true, OOMKillDelta: 1}}}
	got := capacityFrom(r, false)
	if !strings.Contains(got.PagingReason, "oom_kill_delta=1") || strings.Contains(got.PagingReason, "pswpout_delta=0") {
		t.Fatalf("lost or invented pressure: %+v", got)
	}
}

func TestPhasePagingRebuiltFromSealedArtifactSize(t *testing.T) {
	r := &record.Record{Manifest: &record.RunManifest{Model: record.ModelIdentity{SizeBytes: 1000}}, Paging: []device.PagingDelta{
		device.ProcPagingCounters{ReadBytes: 100, MajFlt: 1}.Subtract(device.ProcPagingCounters{}, "speed"),
	}}
	c := capacityFrom(r, false)
	if !c.Paged || c.PressureFailure || len(c.Paging) != 1 || !strings.Contains(c.PagingReason, "speed paged") || !strings.Contains(c.PagingReason, "read_bytes_delta=100") {
		t.Fatal(c)
	}
	r.Manifest.Model.SizeBytes = 1001
	if c = capacityFrom(r, false); c.Paged || c.Paging[0].State != "below_threshold" {
		t.Fatal(c)
	}
	r.Manifest.Model.SizeBytes = 0
	if c = capacityFrom(r, false); c.Paged || c.Paging[0].State != "unknown" {
		t.Fatal(c)
	}
	r.Paging = append(r.Paging, device.ProcPagingCounters{Pswpout: 1}.Subtract(device.ProcPagingCounters{}, "checks"))
	if c = capacityFrom(r, false); !c.Paged || !c.PressureFailure || !strings.Contains(c.PagingReason, "checks") {
		t.Fatal(c)
	}
}
