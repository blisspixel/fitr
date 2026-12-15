package advise

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	ResidencyResident                = "resident"
	ResidencyPaged                   = "paged"
	ResidencyExceedsStorageBackedLim = "exceeds_storage_backed_limit"
	ResidencyUnknown                 = "unknown"
)

// ResidencyProjection predicts before download/load whether an artifact fits
// resident in the accelerator pool or can load only by paging file-backed
// weights from storage (#146).
type ResidencyProjection struct {
	State                string `json:"state"`
	ArtifactBytes        int64  `json:"artifact_bytes"`
	AcceleratorPoolBytes *int64 `json:"accelerator_pool_bytes"`
	HostAvailableBytes   *int64 `json:"host_available_bytes"`
	ShortfallBytes       *int64 `json:"shortfall_bytes,omitempty"`
	Consequence          string `json:"consequence,omitempty"`
}

// ProjectResidency compares declared artifact bytes (all shards and companions)
// against accelerator pool bytes. Missing pool evidence yields "unknown".
func ProjectResidency(artifactBytes int64, poolBytes, hostAvailableBytes *int64) ResidencyProjection {
	proj := ResidencyProjection{
		State:                ResidencyUnknown,
		ArtifactBytes:        artifactBytes,
		AcceleratorPoolBytes: copyInt64Ptr(poolBytes),
		HostAvailableBytes:   copyInt64Ptr(hostAvailableBytes),
	}
	if artifactBytes <= 0 || poolBytes == nil || *poolBytes <= 0 {
		return proj
	}
	if artifactBytes <= *poolBytes {
		proj.State = ResidencyResident
		return proj
	}
	shortfall := artifactBytes - *poolBytes
	proj.ShortfallBytes = &shortfall
	proj.State = ResidencyPaged
	proj.Consequence = "prefill and decode depend on storage bandwidth; a load test does not establish usable speed"
	return proj
}

// ProcPagingCounters captures Linux procfs/vmstat paging counters before and
// after a measured phase (/proc/PID/stat majflt, /proc/PID/io read_bytes,
// /proc/vmstat pswpin & pswpout).
type ProcPagingCounters struct {
	MajFlt    uint64 `json:"majflt"`
	ReadBytes uint64 `json:"read_bytes"`
	Pswpin    uint64 `json:"pswpin"`
	Pswpout   uint64 `json:"pswpout"`
}

// PhasePagingObservation reports observed paging deltas during one measured
// phase, kept separate from pre-load shortfall projections.
type PhasePagingObservation struct {
	State          string `json:"state"` // "resident" | "paged"
	MajFltDelta    uint64 `json:"majflt_delta"`
	ReadBytesDelta uint64 `json:"read_bytes_delta"`
	PswpinDelta    uint64 `json:"pswpin_delta"`
	PswpoutDelta   uint64 `json:"pswpout_delta"`
	Reason         string `json:"reason,omitempty"`
}

// ClassifyPhasePaging marks a phase "paged" when file reads exceed
// readFractionThreshold * artifactBytes with major faults, or when any swap-in
// or swap-out delta occurred. Zero deltas leave the phase "resident".
func ClassifyPhasePaging(before, after ProcPagingCounters, artifactBytes int64, readFractionThreshold float64) PhasePagingObservation {
	obs := PhasePagingObservation{State: ResidencyResident}
	if after.MajFlt >= before.MajFlt {
		obs.MajFltDelta = after.MajFlt - before.MajFlt
	}
	if after.ReadBytes >= before.ReadBytes {
		obs.ReadBytesDelta = after.ReadBytes - before.ReadBytes
	}
	if after.Pswpin >= before.Pswpin {
		obs.PswpinDelta = after.Pswpin - before.Pswpin
	}
	if after.Pswpout >= before.Pswpout {
		obs.PswpoutDelta = after.Pswpout - before.Pswpout
	}
	if obs.PswpinDelta > 0 || obs.PswpoutDelta > 0 {
		obs.State = ResidencyPaged
		obs.Reason = fmt.Sprintf("paging observed during phase: pswpin_delta=%d pswpout_delta=%d", obs.PswpinDelta, obs.PswpoutDelta)
		return obs
	}
	if readFractionThreshold <= 0 {
		readFractionThreshold = 0.10
	}
	if artifactBytes > 0 && obs.MajFltDelta > 0 && float64(obs.ReadBytesDelta) >= float64(artifactBytes)*readFractionThreshold {
		obs.State = ResidencyPaged
		obs.Reason = fmt.Sprintf("paging observed during phase: read_bytes_delta=%d majflt_delta=%d", obs.ReadBytesDelta, obs.MajFltDelta)
	}
	return obs
}

// ParseProcIOBytes extracts read_bytes from Linux /proc/<pid>/io content.
func ParseProcIOBytes(data []byte) (uint64, bool) {
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != "read_bytes" {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

// ParseProcStatMajFlt extracts field 12 (majflt) from Linux /proc/<pid>/stat.
func ParseProcStatMajFlt(data []byte) (uint64, bool) {
	text := string(data)
	end := strings.LastIndex(text, ") ")
	if end < 0 {
		return 0, false
	}
	fields := strings.Fields(text[end+2:])
	// After ") ", field[0] is state (field 3), so field 12 (majflt) is index 9.
	if len(fields) <= 9 {
		return 0, false
	}
	n, err := strconv.ParseUint(fields[9], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func copyInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func formatResidencyCliff(p ResidencyProjection) string {
	var parts []string
	parts = append(parts, p.State)
	if p.ShortfallBytes != nil && *p.ShortfallBytes > 0 {
		gib := round1(float64(*p.ShortfallBytes) / GiB)
		parts = append(parts, fmt.Sprintf("shortfall %s GiB (%d bytes)", trim1(gib), *p.ShortfallBytes))
	}
	if p.Consequence != "" {
		parts = append(parts, p.Consequence)
	}
	return strings.Join(parts, "; ")
}
