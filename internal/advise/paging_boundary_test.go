package advise

import (
	"math"
	"testing"
)

func TestPagingDoesNotTurnCounterResetsIntoZero(t *testing.T) {
	for _, b := range []ProcPagingCounters{{MajFlt: 1}, {ReadBytes: 1}, {Pswpin: 1}, {Pswpout: 1}} {
		if got := ClassifyPhasePaging(b, ProcPagingCounters{}, 4096, .1); got.State != ResidencyUnknown {
			t.Errorf("reset %+v reported as %s", b, got.State)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), 1.1, -1} {
		if got := ClassifyPhasePaging(ProcPagingCounters{}, ProcPagingCounters{}, 100, v); got.State != ResidencyUnknown {
			t.Errorf("invalid threshold %f produced %s", v, got.State)
		}
	}
	if _, ok := ParseProcIOBytes([]byte("read_bytes: 0\nread_bytes: 1\n")); ok {
		t.Error("duplicate read_bytes accepted")
	}
}
