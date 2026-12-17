package capacity

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReplayAPUChecksBothInputs(t *testing.T) {
	start := time.Unix(60, 0)
	if _, err := NewAPUAvailability(32, 1, 64, 20, start, start.Add(-time.Second)); err == nil {
		t.Fatal("time reversal")
	}
	for _, avail := range []uint64{20, 32, 40} {
		a, err := NewAPUAvailability(32, 0, 64, avail, start, start.Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		o := MemoryObservation{Kind: ObservationCurrentAvailable, ResourceDomain: DomainUnified, Bytes: int64(a.AvailableBytes), Source: a.Source(), ObservedAt: a.MemAvailableAt.Format(time.RFC3339Nano), APU: a}
		data, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		var r MemoryObservation
		if err = json.Unmarshal(data, &r); err != nil || r.Validate() != nil {
			t.Fatalf("readback %v %v", err, r.Validate())
		}
		for i, change := range []func(*MemoryObservation){
			func(m *MemoryObservation) { m.APU = nil },
			func(m *MemoryObservation) { m.APU.GTTUsedBytes = nil },
			func(m *MemoryObservation) { *m.APU.GTTUsedBytes = 4 },
			func(m *MemoryObservation) { m.APU.BindingSide = "neither" },
			func(m *MemoryObservation) { m.APU.Formula = "sum" },
			func(m *MemoryObservation) { m.APU.GTTObservedAt = time.Time{} },
			func(m *MemoryObservation) { m.APU.MemAvailableAt = start },
			func(m *MemoryObservation) { m.APU.Transient = false },
			func(m *MemoryObservation) { m.ResourceDomain = DomainHost },
			func(m *MemoryObservation) { m.APU.MemTotalBytes = 2 },
			func(m *MemoryObservation) { m.Bytes++ },
		} {
			clone := cloneObservation(&r)
			change(clone)
			if clone.Validate() == nil || r.Validate() != nil {
				t.Fatalf("tamper %d, available %d", i, avail)
			}
		}
	}
}
