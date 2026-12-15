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
	Observed          bool   `json:"observed,omitempty"`
}

type AcceleratorPoolFootprint struct {
	Domain                string   `json:"domain"`
	Adapter               string   `json:"adapter,omitempty"`
	GTTUsedBaselineBytes  uint64   `json:"gtt_used_baseline_bytes"`
	GTTUsedPeakBytes      uint64   `json:"gtt_used_peak_bytes"`
	Source                string   `json:"source"`
	Attribution           string   `json:"attribution"` // "adapter-wide"
	BaselineObserved      bool     `json:"baseline_observed,omitempty"`
	BaselinePhase         string   `json:"baseline_phase,omitempty"` // "pre_load" | "in_run" | "unobserved"
	PeakObserved          bool     `json:"peak_observed,omitempty"`
	AppearedPostBaseline  bool     `json:"appeared_post_baseline,omitempty"`
	AdapterChanged        bool     `json:"adapter_changed,omitempty"`
	ObservedAdapters      []string `json:"observed_adapters,omitempty"`
	ExternalDriftAssessed bool     `json:"external_drift_assessed,omitempty"`
	ExternalDriftDetected bool     `json:"external_drift_detected,omitempty"`
}

type SystemFootprint struct {
	MemAvailableMinBytes uint64 `json:"mem_available_min_bytes"`
	SwapUsedDeltaBytes   uint64 `json:"swap_used_delta_bytes"`
	PswpoutDelta         uint64 `json:"pswpout_delta"`
	OOMKillDelta         uint64 `json:"oom_kill_delta"`
	MemAvailableObserved bool   `json:"mem_available_observed,omitempty"`
	SwapDeltaObserved    bool   `json:"swap_delta_observed,omitempty"`
	PswpoutDeltaObserved bool   `json:"pswpout_delta_observed,omitempty"`
	OOMKillDeltaObserved bool   `json:"oom_kill_delta_observed,omitempty"`
}

// ProcessFootprintReceipt records Linux procfs + amdgpu sysfs memory
// observations bound to one local serving listener PID (#143).
type ProcessFootprintReceipt struct {
	Schema                 string                   `json:"schema"`
	PIDBinding             string                   `json:"pid_binding"`
	SampleIntervalMS       int                      `json:"sample_interval_ms"`
	Samples                int                      `json:"samples"`
	AlignedSamples         int                      `json:"aligned_samples,omitempty"`
	Host                   HostFootprint            `json:"host"`
	AcceleratorPool        AcceleratorPoolFootprint `json:"accelerator_pool"`
	System                 SystemFootprint          `json:"system"`
	FootprintBytes         uint64                   `json:"footprint_bytes"`
	Formula                string                   `json:"formula"`
	Contaminated           bool                     `json:"contaminated"`
	ContaminationReasons   []string                 `json:"contamination_reasons,omitempty"`
	FitCleanly             bool                     `json:"fit_cleanly"`
	CapacityFailureReason  string                   `json:"capacity_failure_reason,omitempty"`
	UnresolvedReasons      []string                 `json:"unresolved_reasons,omitempty"`
	ProcessIdentityChanged bool                     `json:"process_identity_changed,omitempty"`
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

// ProcessFootprintObservation carries explicit presence, phase, adapter,
// pressure, and attribution state from a sampler into receipt construction so
// missing counters are never coerced into measured zero deltas or baselines.
type ProcessFootprintObservation struct {
	Adapter                string
	ObservedAdapters       []string
	SampleIntervalMS       int
	Samples                int
	AlignedSamples         int
	Host                   PeakHostCounters
	HostObserved           bool
	GTTBaseline            uint64
	GTTPeak                uint64
	GTTBaselineObserved    bool
	GTTBaselinePhase       string
	GTTPeakObserved        bool
	GTTAppearedPostBase    bool
	AdapterChanged         bool
	System                 SystemFootprint
	OtherRenderHolders     []int
	RenderHoldersScanned   bool
	ExternalDriftAssessed  bool
	ExternalDriftDetected  bool
	ProcessIdentityChanged bool
}

// BuildProcessFootprintReceiptObserved constructs a ProcessFootprintReceipt
// preserving explicit observation presence and failing closed whenever GTT,
// pre-load baseline, adapter identity, pressure counters, or drift attribution
// are absent or disrupted.
func BuildProcessFootprintReceiptObserved(obs ProcessFootprintObservation) ProcessFootprintReceipt {
	var gttDelta uint64
	if obs.GTTBaselineObserved && obs.GTTPeakObserved && !obs.AdapterChanged && obs.GTTPeak >= obs.GTTBaseline {
		gttDelta = obs.GTTPeak - obs.GTTBaseline
	}
	footprint := addUint64Sat(addUint64Sat(gttDelta, obs.Host.RSSAnonPeakBytes), obs.Host.RSSShmemPeakBytes)
	basePhase := obs.GTTBaselinePhase
	if !obs.GTTBaselineObserved {
		basePhase = "unobserved"
	} else if basePhase == "" {
		basePhase = "in_run"
	}
	rec := ProcessFootprintReceipt{
		Schema:           ProcessFootprintSchema,
		PIDBinding:       "listener",
		SampleIntervalMS: obs.SampleIntervalMS,
		Samples:          obs.Samples,
		AlignedSamples:   obs.AlignedSamples,
		Host: HostFootprint{
			RSSAnonPeakBytes:  obs.Host.RSSAnonPeakBytes,
			RSSShmemPeakBytes: obs.Host.RSSShmemPeakBytes,
			RSSFilePeakBytes:  obs.Host.RSSFilePeakBytes,
			Source:            "/proc/PID/status",
			Observed:          obs.HostObserved,
		},
		AcceleratorPool: AcceleratorPoolFootprint{
			Domain:                "unified",
			Adapter:               obs.Adapter,
			GTTUsedBaselineBytes:  obs.GTTBaseline,
			GTTUsedPeakBytes:      obs.GTTPeak,
			Source:                "drm sysfs mem_info_gtt_used",
			Attribution:           "adapter-wide",
			BaselineObserved:      obs.GTTBaselineObserved,
			BaselinePhase:         basePhase,
			PeakObserved:          obs.GTTPeakObserved,
			AppearedPostBaseline:  obs.GTTAppearedPostBase,
			AdapterChanged:        obs.AdapterChanged,
			ObservedAdapters:      append([]string(nil), obs.ObservedAdapters...),
			ExternalDriftAssessed: obs.ExternalDriftAssessed,
			ExternalDriftDetected: obs.ExternalDriftDetected,
		},
		System:                 obs.System,
		FootprintBytes:         footprint,
		Formula:                ProcessFootprintFormula,
		ProcessIdentityChanged: obs.ProcessIdentityChanged,
	}
	applyFootprintContamination(&rec, obs)
	applyFootprintPressure(&rec)
	rec.UnresolvedReasons = collectFootprintUnresolvedReasons(rec, obs)
	return rec
}

func applyFootprintContamination(rec *ProcessFootprintReceipt, obs ProcessFootprintObservation) {
	if len(obs.OtherRenderHolders) > 0 {
		rec.Contaminated = true
		rec.ContaminationReasons = append(rec.ContaminationReasons,
			fmt.Sprintf("another process (%d holder(s)) holds an open /dev/dri/renderD* handle", len(obs.OtherRenderHolders)))
	}
	if obs.ExternalDriftDetected {
		rec.Contaminated = true
		rec.ContaminationReasons = append(rec.ContaminationReasons,
			"adapter-wide GTT baseline drifted independently of the measured PID")
	}
}

func applyFootprintPressure(rec *ProcessFootprintReceipt) {
	sys := rec.System
	measuredFailure := (sys.SwapDeltaObserved && sys.SwapUsedDeltaBytes > 0) ||
		(sys.PswpoutDeltaObserved && sys.PswpoutDelta > 0) ||
		(sys.OOMKillDeltaObserved && sys.OOMKillDelta > 0)
	if measuredFailure {
		rec.FitCleanly = false
		rec.CapacityFailureReason = fmt.Sprintf(
			"configuration did not fit cleanly: swap_used_delta=%d pswpout_delta=%d oom_kill_delta=%d",
			sys.SwapUsedDeltaBytes, sys.PswpoutDelta, sys.OOMKillDelta)
		return
	}
	rec.FitCleanly = sys.SwapDeltaObserved && sys.PswpoutDeltaObserved && sys.OOMKillDeltaObserved
}

func collectFootprintUnresolvedReasons(rec ProcessFootprintReceipt, obs ProcessFootprintObservation) []string {
	var reasons []string
	if !rec.Host.Observed {
		reasons = append(reasons, "host RSS (/proc/PID/status) was not observed")
	}
	switch {
	case rec.AcceleratorPool.AppearedPostBaseline:
		reasons = append(reasons, "accelerator GTT first appeared after baseline; pre-load baseline is unavailable")
	case !rec.AcceleratorPool.BaselineObserved:
		reasons = append(reasons, "accelerator GTT pre-load baseline was not observed")
	case rec.AcceleratorPool.BaselinePhase != "pre_load":
		reasons = append(reasons, "accelerator GTT baseline was not captured pre-load")
	}
	if rec.AcceleratorPool.BaselineObserved && !rec.AcceleratorPool.PeakObserved {
		reasons = append(reasons, "in-run accelerator GTT peak was not observed")
	}
	if rec.AcceleratorPool.AdapterChanged {
		reasons = append(reasons, "accelerator GTT adapter changed during sampling")
	}
	if rec.AlignedSamples <= 0 {
		reasons = append(reasons, "no aligned host RSS and GTT observation on a single adapter")
	}
	if !obs.RenderHoldersScanned {
		reasons = append(reasons, "render-node holder contention was not assessed")
	}
	if !rec.AcceleratorPool.ExternalDriftAssessed {
		reasons = append(reasons, "external adapter-wide GTT drift was not assessed")
	}
	if !rec.System.SwapDeltaObserved {
		reasons = append(reasons, "swap usage delta (/proc/meminfo) was not observed")
	}
	if !rec.System.PswpoutDeltaObserved || !rec.System.OOMKillDeltaObserved {
		reasons = append(reasons, "vmstat swap-out/OOM pressure deltas (/proc/vmstat) were not observed")
	}
	if rec.ProcessIdentityChanged {
		reasons = append(reasons, "listener process identity changed or became unavailable during sampling")
	}
	return reasons
}

// BuildProcessFootprintReceipt computes the canonical Linux resident footprint
// receipt from explicit complete host, adapter-wide GTT, and system counters,
// excluding RssFile and flagging render-node contention, external GTT drift,
// swap-out, and OOM kills.
func BuildProcessFootprintReceipt(
	adapter string, sampleIntervalMS, samples int,
	host PeakHostCounters, gttBaseline, gttPeak uint64,
	sys SystemFootprint, otherRenderHolders []int, externalGTTDrift bool,
) ProcessFootprintReceipt {
	hasGTT := strings.TrimSpace(adapter) != "" && samples > 0
	sys.SwapDeltaObserved = true
	sys.PswpoutDeltaObserved = true
	sys.OOMKillDeltaObserved = true
	if sys.MemAvailableMinBytes > 0 {
		sys.MemAvailableObserved = true
	}
	var adapters []string
	if strings.TrimSpace(adapter) != "" {
		adapters = []string{adapter}
	}
	aligned := 0
	if hasGTT {
		aligned = samples
	}
	return BuildProcessFootprintReceiptObserved(ProcessFootprintObservation{
		Adapter:               adapter,
		ObservedAdapters:      adapters,
		SampleIntervalMS:      sampleIntervalMS,
		Samples:               samples,
		AlignedSamples:        aligned,
		Host:                  host,
		HostObserved:          samples > 0,
		GTTBaseline:           gttBaseline,
		GTTPeak:               gttPeak,
		GTTBaselineObserved:   hasGTT,
		GTTBaselinePhase:      "pre_load",
		GTTPeakObserved:       hasGTT,
		System:                sys,
		OtherRenderHolders:    otherRenderHolders,
		RenderHoldersScanned:  true,
		ExternalDriftAssessed: true,
		ExternalDriftDetected: externalGTTDrift,
	})
}

// CanSatisfyExactContextResidentClaim reports whether a footprint receipt may
// satisfy exact_context_resident_bytes for llama-server (requires verified
// context, pre-load GTT baseline, aligned in-run samples on one adapter,
// measured zero pressure deltas, assessed clean external drift, and intact
// process identity). Incomplete historical receipts stay false.
func (r ProcessFootprintReceipt) CanSatisfyExactContextResidentClaim(contextVerified bool) bool {
	return r.Schema == ProcessFootprintSchema &&
		contextVerified &&
		!r.Contaminated &&
		r.FitCleanly &&
		r.CapacityFailureReason == "" &&
		len(r.UnresolvedReasons) == 0 &&
		r.Samples > 0 &&
		r.AlignedSamples > 0 &&
		r.FootprintBytes > 0 &&
		r.Host.Observed &&
		r.AcceleratorPool.Adapter != "" &&
		r.AcceleratorPool.BaselineObserved &&
		r.AcceleratorPool.BaselinePhase == "pre_load" &&
		r.AcceleratorPool.PeakObserved &&
		!r.AcceleratorPool.AppearedPostBaseline &&
		!r.AcceleratorPool.AdapterChanged &&
		r.AcceleratorPool.ExternalDriftAssessed &&
		!r.AcceleratorPool.ExternalDriftDetected &&
		r.System.SwapDeltaObserved &&
		r.System.PswpoutDeltaObserved &&
		r.System.OOMKillDeltaObserved &&
		!r.ProcessIdentityChanged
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
