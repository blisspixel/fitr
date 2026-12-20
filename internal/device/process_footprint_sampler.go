package device

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
)

const (
	defaultFootprintSampleInterval = 500 * time.Millisecond
	minFootprintSampleInterval     = 50 * time.Millisecond
	maxFootprintSampleInterval     = 10 * time.Second
)

// FootprintSampleSources supplies bounded procfs and sysfs readings for a
// ProcessFootprintSampler. Injectable so unit tests exercise every edge case
// portably across OSes.
type FootprintSampleSources struct {
	ReadStatus          func() (ProcStatusRSS, error)
	ReadMemInfo         func() (memAvailable, swapUsed uint64, ok bool)
	ReadVMStat          func() (pswpout, oomKill uint64, ok bool)
	ReadGTTUsed         func() (adapter string, used uint64, ok bool)
	OtherRenderHolders  func() (holders []int, complete bool)
	AssessExternalDrift func() (drifted bool, assessed bool)
	ReadProcessIdentity func() (string, bool)
	readClientGTT       func(adapter string, before uint64) (drmClient, string)
}

// ParseProcMemInfoCounters extracts MemAvailable and SwapUsed (SwapTotal -
// SwapFree) in bytes from Linux /proc/meminfo content. Returns ok=true only
// when MemAvailable, SwapTotal, and SwapFree are all present and valid so a
// missing swap counter is never reported as measured zero swap usage.
func ParseProcMemInfoCounters(data []byte) (memAvailable, swapUsed uint64, ok bool) {
	v, ok := procKB(data, [3]string{"MemAvailable", "SwapTotal", "SwapFree"})
	if !ok || v[1] < v[2] {
		return 0, 0, false
	}
	return v[0], v[1] - v[2], true
}

// DefaultLinuxFootprintSources returns bounded procfs/sysfs readers anchored at
// procRoot (e.g. "/proc") and sysDRMRoot (e.g. "/sys/class/drm") for pid.
func DefaultLinuxFootprintSources(procRoot, sysDRMRoot string, pid int) FootprintSampleSources {
	return FootprintSampleSources{
		ReadStatus: func() (ProcStatusRSS, error) {
			return ReadProcStatusRSS(procRoot, pid)
		},
		ReadMemInfo: func() (uint64, uint64, bool) {
			b, err := boundedio.ReadFile(filepath.Join(procRoot, "meminfo"), maxProcFileBytes)
			if err != nil {
				return 0, 0, false
			}
			return ParseProcMemInfoCounters(b)
		},
		ReadVMStat: func() (uint64, uint64, bool) {
			b, err := boundedio.ReadFile(filepath.Join(procRoot, "vmstat"), maxProcFileBytes)
			if err != nil {
				return 0, 0, false
			}
			vm := ParseProcVMStat(b)
			pswp, okP := vm["pswpout"]
			oom, okO := vm["oom_kill"]
			if !okP || !okO {
				return 0, 0, false
			}
			return pswp, oom, true
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			return readSingleDRMGTTUsed(sysDRMRoot)
		},
		readClientGTT: func(adapter string, before uint64) (drmClient, string) {
			return readListenerGTT(filepath.Join(procRoot, strconv.Itoa(pid)), sysDRMRoot, adapter, before)
		},
		OtherRenderHolders: func() ([]int, bool) {
			return DetectOtherRenderNodeHolders(procRoot, pid)
		},
	}
}

func readSingleDRMGTTUsed(sysDRMRoot string) (string, uint64, bool) {
	entries, err := os.ReadDir(sysDRMRoot)
	if err != nil {
		return "", 0, false
	}
	var adapter string
	var used uint64
	for _, ent := range entries {
		suffix, ok := strings.CutPrefix(ent.Name(), "card")
		if !ok {
			continue
		}
		if _, err := strconv.ParseUint(suffix, 10, 32); err != nil {
			continue
		}
		path := filepath.Join(sysDRMRoot, ent.Name(), "device", "mem_info_gtt_used")
		b, err := boundedio.ReadFile(path, 4096)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || adapter != "" {
			return "", 0, false
		}
		used, err = strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			return "", 0, false
		}
		adapter = ent.Name()
	}
	return adapter, used, adapter != ""
}

// ProcessFootprintSampler continuously records host RSS, adapter-wide GTT,
// MemAvailable, swap/OOM deltas, and render-node contention across a measured
// run (#143).
type ProcessFootprintSampler struct {
	interval time.Duration
	sources  FootprintSampleSources

	mu                    sync.Mutex
	started               bool
	stopped               bool
	stopCh                chan struct{}
	doneCh                chan struct{}
	adapter               string
	observedAdapters      map[string]struct{}
	samples               int
	alignedSamples        int
	samplingGap           bool
	peaksTogether         bool
	belowBaseline         bool
	currentRSS            ProcStatusRSS
	currentGTT            uint64
	client                drmSeries
	haveBaseline          bool
	baselinePhase         string
	hostObserved          bool
	gttBaselineObserved   bool
	gttPeakObserved       bool
	gttAppearedPostBase   bool
	adapterChanged        bool
	gttBaseline           uint64
	gttPeak               uint64
	swapBaseline          uint64
	haveSwapBase          bool
	swapDeltaObserved     bool
	pswpBase              uint64
	oomBase               uint64
	haveVMBase            bool
	pswpDeltaObserved     bool
	oomDeltaObserved      bool
	haveMemAvail          bool
	memAvailMin           uint64
	swapDeltaMax          uint64
	pswpDeltaMax          uint64
	oomDeltaMax           uint64
	hostPeak              PeakHostCounters
	otherHolders          map[int]struct{}
	holderScanGap         bool
	driftAssessedCount    int
	driftUnassessedSeen   bool
	externalDriftDetected bool
	procIdentity          string
	procIdentityObserved  bool
	procIdentityChanged   bool
}

func NewProcessFootprintSampler(interval time.Duration, sources FootprintSampleSources) *ProcessFootprintSampler {
	if interval <= 0 {
		interval = defaultFootprintSampleInterval
	}
	if interval < minFootprintSampleInterval {
		interval = minFootprintSampleInterval
	}
	if interval > maxFootprintSampleInterval {
		interval = maxFootprintSampleInterval
	}
	return &ProcessFootprintSampler{
		interval:         interval,
		sources:          sources,
		otherHolders:     make(map[int]struct{}),
		observedAdapters: make(map[string]struct{}),
	}
}

// CaptureBaseline records initial pre-load GTT, pressure, and process identity
// baselines before load or measurement begins.
func (s *ProcessFootprintSampler) CaptureBaseline() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captureBaselineLocked("pre_load")
}

func (s *ProcessFootprintSampler) captureBaselineLocked(phase string) {
	if s.haveBaseline {
		return
	}
	s.haveBaseline = true
	s.baselinePhase = phase
	if s.sources.ReadGTTUsed != nil {
		if adapter, used, ok := s.sources.ReadGTTUsed(); ok && strings.TrimSpace(adapter) != "" {
			s.adapter = adapter
			s.observedAdapters[adapter] = struct{}{}
			s.gttBaselineObserved = true
			s.gttBaseline = used
			s.gttPeak = used
		}
	}
	if s.sources.ReadMemInfo != nil {
		if avail, swapUsed, ok := s.sources.ReadMemInfo(); ok {
			s.memAvailMin, s.haveMemAvail = avail, true
			s.swapBaseline, s.haveSwapBase = swapUsed, true
		}
	}
	if s.sources.ReadVMStat != nil {
		if pswp, oom, ok := s.sources.ReadVMStat(); ok {
			s.pswpBase, s.oomBase, s.haveVMBase = pswp, oom, true
		}
	}
	if s.sources.ReadProcessIdentity != nil {
		if id, ok := s.sources.ReadProcessIdentity(); ok && strings.TrimSpace(id) != "" {
			s.procIdentity = id
			s.procIdentityObserved = true
		} else {
			s.procIdentityChanged = true
		}
	}
}

// SampleOnce performs one bounded procfs/sysfs observation and updates peaks
// and contention state.
func (s *ProcessFootprintSampler) SampleOnce() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sampleLocked()
}

func (s *ProcessFootprintSampler) sampleLocked() {
	if !s.haveBaseline {
		s.captureBaselineLocked("in_run")
	}
	previous, previousGTT := s.hostPeak, s.gttPeak
	hostOK := s.sampleHostLocked()
	gttOK, sameAdapter := s.sampleGTTLocked()
	if previous.RSSAnonPeakBytes != s.hostPeak.RSSAnonPeakBytes ||
		previous.RSSShmemPeakBytes != s.hostPeak.RSSShmemPeakBytes || previousGTT != s.gttPeak {
		s.peaksTogether = false
	}
	if hostOK && gttOK && sameAdapter {
		s.alignedSamples++
		if s.currentGTT == s.gttPeak && s.currentRSS.RSSAnonBytes == s.hostPeak.RSSAnonPeakBytes &&
			s.currentRSS.RSSShmemBytes == s.hostPeak.RSSShmemPeakBytes {
			s.peaksTogether = true
		}
	} else {
		s.samplingGap = true
	}
	if read := s.sources.readClientGTT; read != nil {
		if !hostOK || !sameAdapter || s.procIdentityChanged || !s.procIdentityObserved {
			s.client.observe(drmClient{}, "incomplete")
		} else {
			s.client.observe(read(s.adapter, s.currentGTT))
		}
	}
	s.sampleSystemLocked()
	s.sampleAttributionLocked()
	if hostOK || gttOK {
		s.samples++
	}
}

func (s *ProcessFootprintSampler) sampleAttributionLocked() {
	if s.sources.OtherRenderHolders != nil {
		holders, complete := s.sources.OtherRenderHolders()
		if !complete {
			s.holderScanGap = true
		}
		for _, pid := range holders {
			s.otherHolders[pid] = struct{}{}
		}
	}
	if s.sources.AssessExternalDrift != nil {
		drifted, assessed := s.sources.AssessExternalDrift()
		if assessed {
			s.driftAssessedCount++
			if drifted {
				s.externalDriftDetected = true
			}
		} else {
			s.driftUnassessedSeen = true
		}
	}
	if s.sources.ReadProcessIdentity != nil {
		id, ok := s.sources.ReadProcessIdentity()
		if !ok || strings.TrimSpace(id) == "" || !s.procIdentityObserved || id != s.procIdentity {
			s.procIdentityChanged = true
		}
	}
}

func (s *ProcessFootprintSampler) sampleHostLocked() bool {
	if s.sources.ReadStatus == nil {
		return false
	}
	rss, err := s.sources.ReadStatus()
	if err != nil {
		return false
	}
	s.hostObserved = true
	s.currentRSS = rss
	s.hostPeak.RSSAnonPeakBytes = max(s.hostPeak.RSSAnonPeakBytes, rss.RSSAnonBytes)
	s.hostPeak.RSSShmemPeakBytes = max(s.hostPeak.RSSShmemPeakBytes, rss.RSSShmemBytes)
	s.hostPeak.RSSFilePeakBytes = max(s.hostPeak.RSSFilePeakBytes, rss.RSSFileBytes)
	return true
}

func (s *ProcessFootprintSampler) sampleGTTLocked() (observed, sameAdapter bool) {
	if s.sources.ReadGTTUsed == nil {
		return false, false
	}
	adapter, used, ok := s.sources.ReadGTTUsed()
	if !ok || strings.TrimSpace(adapter) == "" {
		return false, false
	}
	s.observedAdapters[adapter] = struct{}{}
	if !s.gttBaselineObserved {
		// GTT first appeared after baseline: preserve presence without
		// fabricating a zero pre-load baseline.
		s.gttAppearedPostBase = true
		if s.adapter == "" {
			s.adapter = adapter
		} else if adapter != s.adapter {
			s.adapterChanged = true
		}
		s.gttPeakObserved = true
		if !s.adapterChanged {
			s.gttPeak = max(s.gttPeak, used)
		}
		return true, false
	}
	if adapter != s.adapter {
		s.adapterChanged = true
		return true, false
	}
	s.currentGTT = used
	if used < s.gttBaseline {
		s.belowBaseline = true
	}
	s.gttPeakObserved = true
	s.gttPeak = max(s.gttPeak, used)
	return true, true
}

func (s *ProcessFootprintSampler) sampleSystemLocked() {
	s.sampleMemInfoLocked()
	s.sampleVMStatLocked()
}

func (s *ProcessFootprintSampler) sampleMemInfoLocked() {
	if s.sources.ReadMemInfo == nil {
		return
	}
	avail, swapUsed, ok := s.sources.ReadMemInfo()
	if !ok {
		s.samplingGap = true
		return
	}
	if !s.haveMemAvail || avail < s.memAvailMin {
		s.memAvailMin, s.haveMemAvail = avail, true
	}
	if s.haveSwapBase {
		s.swapDeltaObserved = true
		if swapUsed > s.swapBaseline {
			s.swapDeltaMax = max(s.swapDeltaMax, swapUsed-s.swapBaseline)
		}
	}
}

func (s *ProcessFootprintSampler) sampleVMStatLocked() {
	if s.sources.ReadVMStat == nil || !s.haveVMBase {
		return
	}
	pswp, oom, ok := s.sources.ReadVMStat()
	if !ok {
		s.samplingGap = true
		return
	}
	if pswp < s.pswpBase+s.pswpDeltaMax || oom < s.oomBase+s.oomDeltaMax {
		s.haveVMBase = false
		s.pswpDeltaObserved, s.oomDeltaObserved = false, false
		return
	}
	s.pswpDeltaObserved = true
	s.oomDeltaObserved = true
	if pswp > s.pswpBase {
		s.pswpDeltaMax = max(s.pswpDeltaMax, pswp-s.pswpBase)
	}
	if oom > s.oomBase {
		s.oomDeltaMax = max(s.oomDeltaMax, oom-s.oomBase)
	}
}

// Start begins periodic background sampling until Stop is called or ctx ends.
func (s *ProcessFootprintSampler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started || s.stopped {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	s.sampleLocked()
	stopCh, doneCh, interval := s.stopCh, s.doneCh, s.interval
	s.mu.Unlock()

	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				s.SampleOnce()
			}
		}
	}()
}

// Stop halts background sampling, takes one final reading, and builds the
// sealed ProcessFootprintReceipt.
func (s *ProcessFootprintSampler) Stop() ProcessFootprintReceipt {
	s.mu.Lock()
	if s.started && !s.stopped {
		s.stopped = true
		close(s.stopCh)
		doneCh := s.doneCh
		s.mu.Unlock()
		<-doneCh
		s.mu.Lock()
	} else {
		s.stopped = true
	}
	defer s.mu.Unlock()

	s.sampleLocked()
	return s.receiptLocked()
}

func (s *ProcessFootprintSampler) receiptLocked() ProcessFootprintReceipt {
	holders := make([]int, 0, len(s.otherHolders))
	for pid := range s.otherHolders {
		holders = append(holders, pid)
	}
	sort.Ints(holders)
	adapters := make([]string, 0, len(s.observedAdapters))
	for a := range s.observedAdapters {
		adapters = append(adapters, a)
	}
	sort.Strings(adapters)
	sys := SystemFootprint{
		MemAvailableMinBytes: s.memAvailMin,
		SwapUsedDeltaBytes:   s.swapDeltaMax,
		PswpoutDelta:         s.pswpDeltaMax,
		OOMKillDelta:         s.oomDeltaMax,
		MemAvailableObserved: s.haveMemAvail,
		SwapDeltaObserved:    s.swapDeltaObserved,
		PswpoutDeltaObserved: s.pswpDeltaObserved,
		OOMKillDeltaObserved: s.oomDeltaObserved,
	}
	rec := BuildProcessFootprintReceiptObserved(ProcessFootprintObservation{
		Adapter:                s.adapter,
		ObservedAdapters:       adapters,
		SampleIntervalMS:       int(s.interval / time.Millisecond),
		Samples:                s.samples,
		AlignedSamples:         s.alignedSamples,
		Host:                   s.hostPeak,
		HostObserved:           s.hostObserved,
		GTTBaseline:            s.gttBaseline,
		GTTPeak:                s.gttPeak,
		GTTBaselineObserved:    s.gttBaselineObserved,
		GTTBaselinePhase:       s.baselinePhase,
		GTTPeakObserved:        s.gttPeakObserved,
		GTTAppearedPostBase:    s.gttAppearedPostBase,
		AdapterChanged:         s.adapterChanged,
		System:                 sys,
		OtherRenderHolders:     holders,
		RenderHoldersScanned:   s.sources.OtherRenderHolders != nil && !s.holderScanGap,
		ExternalDriftAssessed:  s.driftAssessedCount > 0 && !s.driftUnassessedSeen,
		ExternalDriftDetected:  s.externalDriftDetected,
		ProcessIdentityChanged: s.procIdentityChanged,
		IdentityUnavailable:    !s.procIdentityObserved,
		SamplingGap:            s.samplingGap,
		DisjointPeaks:          s.alignedSamples > 0 && !s.samplingGap && !s.belowBaseline && !s.peaksTogether,
		BelowBaseline:          s.belowBaseline,
	})
	if s.sources.readClientGTT != nil {
		summary := s.client.summary
		rec.ClientGTT = &summary
	}
	return rec
}
