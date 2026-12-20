package device

import (
	"errors"
	"fmt"
	"io"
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
	ClientGTT              *DRMClientGTT            `json:"client_gtt,omitempty"`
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

// procKB reads exactly one value per selected key, preserving declared zero.
func procKB(data []byte, names [3]string) ([3]uint64, bool) {
	var values [3]uint64
	var seen [3]bool
	for line := range strings.SplitSeq(string(data), "\n") {
		key, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		for i, name := range names {
			if strings.TrimSpace(key) != name {
				continue
			}
			fields := strings.Fields(rest)
			if seen[i] || len(fields) != 2 || fields[1] != "kB" {
				return [3]uint64{}, false
			}
			kb, err := strconv.ParseUint(fields[0], 10, 64)
			if err != nil || kb > math.MaxUint64/1024 {
				return [3]uint64{}, false
			}
			seen[i], values[i] = true, kb*1024
		}
	}
	return values, seen[0] && seen[1] && seen[2]
}

func parseStatusRSS(data []byte) (ProcStatusRSS, bool) {
	v, ok := procKB(data, [3]string{"RssAnon", "RssShmem", "RssFile"})
	return ProcStatusRSS{RSSAnonBytes: v[0], RSSShmemBytes: v[1], RSSFileBytes: v[2]}, ok
}

func ParseProcStatusRSS(data []byte) ProcStatusRSS {
	rss, _ := parseStatusRSS(data)
	return rss
}

func ParseProcVMStat(data []byte) map[string]uint64 {
	out := map[string]uint64{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		key := fields[0]
		if seen[key] || len(fields) != 2 {
			delete(out, key)
			seen[key] = true
			continue
		}
		seen[key] = true
		if v, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
			out[key] = v
		}
	}
	return out
}

// DetectOtherRenderNodeHolders returns positive observations even when access
// or scan limits prevent ruling out other holders among visible processes.
func DetectOtherRenderNodeHolders(procRoot string, targetPID int) ([]int, bool) {
	const maxEntries = 4096 + 256 // allow room for non-process procfs entries
	root, err := os.Open(procRoot)
	if err != nil {
		return nil, false
	}
	defer root.Close()
	names, err := root.Readdirnames(maxEntries + 1)
	complete := err == nil && len(names) <= maxEntries
	var others []int
	scanned := 0
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil || pid <= 0 || pid == targetPID {
			continue
		}
		scanned++
		if scanned > 4096 {
			return others, false
		}
		held, ok := procHoldsRenderNode(filepath.Join(procRoot, name, "fd"))
		complete = complete && ok
		if held {
			others = append(others, pid)
		}
	}
	return others, complete
}

func procHoldsRenderNode(fdDir string) (held, complete bool) {
	const limit = 256
	// Keep the directory open while reading links, including our own fd.
	dir, err := os.Open(fdDir)
	if err != nil {
		return false, false
	}
	defer dir.Close()
	names, err := dir.Readdirnames(limit + 1)
	complete = (err == nil || errors.Is(err, io.EOF)) && len(names) <= limit
	for _, name := range names[:min(len(names), limit)] {
		target, err := os.Readlink(filepath.Join(fdDir, name))
		if err != nil {
			complete = false
			continue
		}
		if strings.HasPrefix(target, "/dev/dri/renderD") {
			held = true
		}
	}
	return held, complete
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
	IdentityUnavailable    bool
	SamplingGap            bool
	DisjointPeaks          bool
	BelowBaseline          bool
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
	rec.UnresolvedReasons = collectFootprintUnresolvedReasons(rec, obs)
	applyFootprintPressure(&rec)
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

// PressureReason uses only measured deltas. A missing counter has no value
// even when another counter was positive.
func (sys SystemFootprint) PressureReason() string {
	var reasons []string
	add := func(key string, observed bool, value uint64) {
		if observed && value > 0 {
			reasons = append(reasons, fmt.Sprintf("%s=%d", key, value))
		}
	}
	add("swap_used_delta", sys.SwapDeltaObserved, sys.SwapUsedDeltaBytes)
	add("pswpout_delta", sys.PswpoutDeltaObserved, sys.PswpoutDelta)
	add("oom_kill_delta", sys.OOMKillDeltaObserved, sys.OOMKillDelta)
	if len(reasons) == 0 {
		return ""
	}
	return "configuration did not fit cleanly under system memory pressure (" + strings.Join(reasons, ", ") + ")"
}

func applyFootprintPressure(rec *ProcessFootprintReceipt) {
	sys := rec.System
	rec.CapacityFailureReason = sys.PressureReason()
	// Zero pressure deltas alone cannot establish a clean fit on a shared adapter.
	rec.FitCleanly = !rec.Contaminated && len(rec.UnresolvedReasons) == 0 && sys.observedNoPressure()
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
	} else if obs.SamplingGap || rec.AlignedSamples < rec.Samples {
		reasons = append(reasons, "an RSS, GTT or pressure sample is incomplete")
	}
	if obs.DisjointPeaks {
		reasons = append(reasons, "the RSS and GTT component peaks did not occur in one sample")
	}
	if obs.BelowBaseline {
		reasons = append(reasons, "adapter GTT usage fell below the initial baseline")
	}
	if obs.IdentityUnavailable {
		reasons = append(reasons, "listener process identity was not observed")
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
		r.PIDBinding == "listener" && r.Formula == ProcessFootprintFormula &&
		r.SampleIntervalMS > 0 && r.AlignedSamples == r.Samples &&
		r.ValidClientGTT() &&
		r.consistentFootprint() &&
		r.System.observedNoPressure() &&
		len(r.ContaminationReasons) == 0 &&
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
	rss, ok := parseStatusRSS(b)
	if !ok {
		return ProcStatusRSS{}, errors.New("incomplete or invalid process RSS counters")
	}
	return rss, nil
}

func addUint64Sat(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

func (r ProcessFootprintReceipt) consistentFootprint() bool {
	pool := r.AcceleratorPool
	if pool.GTTUsedPeakBytes < pool.GTTUsedBaselineBytes || r.Host.RSSAnonPeakBytes > math.MaxUint64-r.Host.RSSShmemPeakBytes {
		return false
	}
	host := r.Host.RSSAnonPeakBytes + r.Host.RSSShmemPeakBytes
	delta := pool.GTTUsedPeakBytes - pool.GTTUsedBaselineBytes
	return delta <= math.MaxUint64-host && r.FootprintBytes == host+delta
}

func (sys SystemFootprint) observedNoPressure() bool {
	return sys.SwapDeltaObserved && sys.SwapUsedDeltaBytes == 0 &&
		sys.PswpoutDeltaObserved && sys.PswpoutDelta == 0 &&
		sys.OOMKillDeltaObserved && sys.OOMKillDelta == 0
}
