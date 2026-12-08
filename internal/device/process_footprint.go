package device

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
)

const (
	ProcessFootprintSchema  = "fitr.process-footprint.v1"
	ProcessFootprintFormula = "gtt_peak - gtt_baseline + rss_anon_peak + rss_shmem_peak"
	maxProcFileBytes        = 128 << 10
)

type HostFootprint struct {
	RSSAnonPeakBytes  uint64 `json:"rss_anon_peak_bytes"`
	RSSShmemPeakBytes uint64 `json:"rss_shmem_peak_bytes"`
	RSSFilePeakBytes  uint64 `json:"rss_file_peak_bytes"` // reported, explicitly excluded from footprint
	Source            string `json:"source"`
}

type AcceleratorPoolFootprint struct {
	Domain               string `json:"domain"`
	Adapter              string `json:"adapter,omitempty"`
	GTTUsedBaselineBytes uint64 `json:"gtt_used_baseline_bytes"`
	GTTUsedPeakBytes     uint64 `json:"gtt_used_peak_bytes"`
	Source               string `json:"source"`
	Attribution          string `json:"attribution"` // "adapter-wide"
}

type SystemFootprint struct {
	MemAvailableMinBytes uint64 `json:"mem_available_min_bytes"`
	SwapUsedDeltaBytes   uint64 `json:"swap_used_delta_bytes"`
	PswpoutDelta         uint64 `json:"pswpout_delta"`
	OOMKillDelta         uint64 `json:"oom_kill_delta"`
}

// ProcessFootprintReceipt records Linux procfs + amdgpu sysfs memory
// observations bound to one local serving listener PID (#143).
type ProcessFootprintReceipt struct {
	Schema                string                   `json:"schema"`
	PIDBinding            string                   `json:"pid_binding"`
	SampleIntervalMS      int                      `json:"sample_interval_ms"`
	Samples               int                      `json:"samples"`
	Host                  HostFootprint            `json:"host"`
	AcceleratorPool       AcceleratorPoolFootprint `json:"accelerator_pool"`
	System                SystemFootprint          `json:"system"`
	FootprintBytes        uint64                   `json:"footprint_bytes"`
	Formula               string                   `json:"formula"`
	Contaminated          bool                     `json:"contaminated"`
	ContaminationReasons  []string                 `json:"contamination_reasons,omitempty"`
	FitCleanly            bool                     `json:"fit_cleanly"`
	CapacityFailureReason string                   `json:"capacity_failure_reason,omitempty"`
}

// ProcStatusRSS holds anonymous, shared, and file-backed resident bytes parsed
// from Linux /proc/<pid>/status.
type ProcStatusRSS struct {
	RSSAnonBytes  uint64
	RSSShmemBytes uint64
	RSSFileBytes  uint64
}

func ParseProcStatusRSS(data []byte) ProcStatusRSS {
	var out ProcStatusRSS
	for _, line := range strings.Split(string(data), "\n") {
		k, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil || kb > math.MaxUint64/1024 {
			continue
		}
		bytesVal := kb * 1024
		switch strings.TrimSpace(k) {
		case "RssAnon":
			out.RSSAnonBytes = bytesVal
		case "RssShmem":
			out.RSSShmemBytes = bytesVal
		case "RssFile":
			out.RSSFileBytes = bytesVal
		}
	}
	return out
}

func ParseProcVMStat(data []byte) map[string]uint64 {
	out := map[string]uint64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if v, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
			out[fields[0]] = v
		}
	}
	return out
}

// DetectOtherRenderNodeHolders scans a bounded procfs root for any PID other
// than targetPID holding an open /dev/dri/renderD* descriptor.
func DetectOtherRenderNodeHolders(procRoot string, targetPID int) []int {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil
	}
	var others []int
	scanned := 0
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 0 || pid == targetPID {
			continue
		}
		scanned++
		if scanned > 4096 {
			break
		}
		if procHoldsRenderNode(filepath.Join(procRoot, ent.Name(), "fd")) {
			others = append(others, pid)
		}
	}
	return others
}

func procHoldsRenderNode(fdDir string) bool {
	fds, err := os.ReadDir(fdDir)
	if err != nil {
		return false
	}
	limit := min(len(fds), 256)
	for i := range limit {
		target, err := os.Readlink(filepath.Join(fdDir, fds[i].Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, "/dev/dri/renderD") {
			return true
		}
	}
	return false
}

// BuildProcessFootprintReceipt computes the canonical Linux resident footprint
// receipt from observed host, adapter-wide GTT, and system counters, excluding
// RssFile and flagging render-node contention, external GTT drift, swap-out,
// and OOM kills.
func BuildProcessFootprintReceipt(
	adapter string, sampleIntervalMS, samples int,
	host PeakHostCounters, gttBaseline, gttPeak uint64,
	sys SystemFootprint, otherRenderHolders []int, externalGTTDrift bool,
) ProcessFootprintReceipt {
	var gttDelta uint64
	if gttPeak >= gttBaseline {
		gttDelta = gttPeak - gttBaseline
	}
	footprint := addUint64Sat(addUint64Sat(gttDelta, host.RSSAnonPeakBytes), host.RSSShmemPeakBytes)
	rec := ProcessFootprintReceipt{
		Schema:           ProcessFootprintSchema,
		PIDBinding:       "listener",
		SampleIntervalMS: sampleIntervalMS,
		Samples:          samples,
		Host: HostFootprint{
			RSSAnonPeakBytes:  host.RSSAnonPeakBytes,
			RSSShmemPeakBytes: host.RSSShmemPeakBytes,
			RSSFilePeakBytes:  host.RSSFilePeakBytes,
			Source:            "/proc/PID/status",
		},
		AcceleratorPool: AcceleratorPoolFootprint{
			Domain:               "unified",
			Adapter:              adapter,
			GTTUsedBaselineBytes: gttBaseline,
			GTTUsedPeakBytes:     gttPeak,
			Source:               "drm sysfs mem_info_gtt_used",
			Attribution:          "adapter-wide",
		},
		System:         sys,
		FootprintBytes: footprint,
		Formula:        ProcessFootprintFormula,
		FitCleanly:     true,
	}
	if len(otherRenderHolders) > 0 {
		rec.Contaminated = true
		rec.ContaminationReasons = append(rec.ContaminationReasons,
			fmt.Sprintf("another process (%d holder(s)) holds an open /dev/dri/renderD* handle", len(otherRenderHolders)))
	}
	if externalGTTDrift {
		rec.Contaminated = true
		rec.ContaminationReasons = append(rec.ContaminationReasons,
			"adapter-wide GTT baseline drifted independently of the measured PID")
	}
	if sys.PswpoutDelta > 0 || sys.SwapUsedDeltaBytes > 0 || sys.OOMKillDelta > 0 {
		rec.FitCleanly = false
		rec.CapacityFailureReason = fmt.Sprintf(
			"configuration did not fit cleanly: swap_used_delta=%d pswpout_delta=%d oom_kill_delta=%d",
			sys.SwapUsedDeltaBytes, sys.PswpoutDelta, sys.OOMKillDelta)
	}
	return rec
}

// CanSatisfyExactContextResidentClaim reports whether a footprint receipt may
// satisfy exact_context_resident_bytes for llama-server (requires verified
// context, uncontaminated adapter attribution, and no swap/OOM failure).
func (r ProcessFootprintReceipt) CanSatisfyExactContextResidentClaim(contextVerified bool) bool {
	return r.Schema == ProcessFootprintSchema &&
		contextVerified &&
		!r.Contaminated &&
		r.FitCleanly &&
		r.Samples > 0 &&
		r.FootprintBytes > 0
}

type PeakHostCounters struct {
	RSSAnonPeakBytes  uint64
	RSSShmemPeakBytes uint64
	RSSFilePeakBytes  uint64
}

// ReadProcStatusRSS reads /proc/<pid>/status from procRoot with a strict size cap.
func ReadProcStatusRSS(procRoot string, pid int) (ProcStatusRSS, error) {
	b, err := boundedio.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "status"), maxProcFileBytes)
	if err != nil {
		return ProcStatusRSS{}, err
	}
	return ParseProcStatusRSS(b), nil
}

func addUint64Sat(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}
