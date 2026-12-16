package advise

import (
	"fmt"
	"strings"

	"github.com/blisspixel/fitr/internal/device"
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
	proj.Consequence = "host memory may cover the gap. Paging is unverified. Repeated disk reads can make storage bandwidth limit speed."
	return proj
}

// Keep advise callers on the same parser and policy as measured phases.
type ProcPagingCounters = device.ProcPagingCounters
type PhasePagingObservation = device.PhasePagingObservation

func ClassifyPhasePaging(before, after ProcPagingCounters, size int64, threshold float64) PhasePagingObservation {
	return device.ClassifyPhasePaging(before, after, size, threshold)
}

func ParseProcIOBytes(data []byte) (uint64, bool)    { return device.ParseProcIOBytes(data) }
func ParseProcStatMajFlt(data []byte) (uint64, bool) { return device.ParseProcStatMajFlt(data) }

func copyInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func formatResidencyCliff(p ResidencyProjection) string {
	var parts []string
	parts = append(parts, "projected "+p.State)
	if p.ShortfallBytes != nil && *p.ShortfallBytes > 0 {
		gib := round1(float64(*p.ShortfallBytes) / GiB)
		parts = append(parts, fmt.Sprintf("shortfall %s GiB (%d bytes)", trim1(gib), *p.ShortfallBytes))
	}
	if p.Consequence != "" {
		parts = append(parts, p.Consequence)
	}
	return strings.Join(parts, "; ")
}
