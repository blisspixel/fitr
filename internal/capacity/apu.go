package capacity

import (
	"errors"
	"time"
)

const APUAvailabilityFormula = "min(gtt_total - gtt_used, MemAvailable)"
const apuSourcePrefix = "Linux APU transient v1: "

// APUAvailabilityObservation retains independent Linux unified-pool readings.
// A measured zero used counter must survive JSON separately from absence.
type APUAvailabilityObservation struct {
	MemTotalBytes     uint64    `json:"mem_total_bytes"`
	GTTTotalBytes     uint64    `json:"gtt_total_bytes"`
	GTTUsedBytes      *uint64   `json:"gtt_used_bytes"`
	GTTHeadroomBytes  uint64    `json:"gtt_headroom_bytes"`
	MemAvailableBytes uint64    `json:"mem_available_bytes"`
	AvailableBytes    uint64    `json:"available_bytes"`
	BindingSide       string    `json:"binding_side"`
	Formula           string    `json:"formula"`
	GTTObservedAt     time.Time `json:"gtt_observed_at"`
	MemAvailableAt    time.Time `json:"mem_available_observed_at"`
	Transient         bool      `json:"transient"`
}

func NewAPUAvailability(total, used, ram, available uint64, gttAt, memAt time.Time) (*APUAvailabilityObservation, error) {
	if total == 0 || total > ram || used > total || available > ram || gttAt.IsZero() || memAt.Before(gttAt) {
		return nil, errors.New("inconsistent unified pool counters or timestamps")
	}
	headroom := total - used
	side := "gtt_headroom"
	if available < headroom {
		side = "host_mem_available"
	}
	return &APUAvailabilityObservation{
		MemTotalBytes: ram, GTTTotalBytes: total, GTTUsedBytes: &used, GTTHeadroomBytes: headroom,
		MemAvailableBytes: available, AvailableBytes: min(headroom, available),
		BindingSide: side, Formula: APUAvailabilityFormula,
		GTTObservedAt: gttAt.UTC(), MemAvailableAt: memAt.UTC(), Transient: true,
	}, nil
}

func (a APUAvailabilityObservation) Source() string {
	return apuSourcePrefix + APUAvailabilityFormula + " [binding=" + a.BindingSide + "]"
}

func (o MemoryObservation) validateAPU() error {
	a := o.APU
	if a == nil || a.GTTUsedBytes == nil || o.Kind != ObservationCurrentAvailable || o.ResourceDomain != DomainUnified {
		return errors.New("missing or misplaced unified pool inputs")
	}
	want, err := NewAPUAvailability(a.GTTTotalBytes, *a.GTTUsedBytes, a.MemTotalBytes, a.MemAvailableBytes, a.GTTObservedAt, a.MemAvailableAt)
	if err != nil {
		return err
	}
	if !a.Transient || a.Formula != want.Formula || a.AvailableBytes != want.AvailableBytes ||
		a.GTTHeadroomBytes != want.GTTHeadroomBytes || a.BindingSide != want.BindingSide ||
		o.Source != want.Source() || uint64(o.Bytes) != want.AvailableBytes || o.ObservedAt != want.MemAvailableAt.Format(time.RFC3339Nano) {
		return errors.New("unified pool observation disagrees with its inputs")
	}
	return nil
}
