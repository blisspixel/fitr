package device

import (
	"context"
	"math"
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
	ReadStatus         func() (ProcStatusRSS, error)
	ReadMemInfo        func() (memAvailable, swapUsed uint64, ok bool)
	ReadVMStat         func() (pswpout, oomKill uint64, ok bool)
	ReadGTTUsed        func() (adapter string, used uint64, ok bool)
	OtherRenderHolders func() []int
}

// ParseProcMemInfoCounters extracts MemAvailable and SwapUsed (SwapTotal -
// SwapFree) in bytes from Linux /proc/meminfo content.
func ParseProcMemInfoCounters(data []byte) (memAvailable, swapUsed uint64, ok bool) {
	var haveAvail, haveSwapTotal, haveSwapFree bool
	var swapTotal, swapFree uint64
	for _, line := range strings.Split(string(data), "\n") {
		k, rest, cut := strings.Cut(line, ":")
		if !cut {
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
		val := kb * 1024
		switch strings.TrimSpace(k) {
		case "MemAvailable":
			memAvailable, haveAvail = val, true
		case "SwapTotal":
			swapTotal, haveSwapTotal = val, true
		case "SwapFree":
			swapFree, haveSwapFree = val, true
		}
	}
	if haveSwapTotal && haveSwapFree && swapTotal >= swapFree {
		swapUsed = swapTotal - swapFree
	}
	return memAvailable, swapUsed, haveAvail || (haveSwapTotal && haveSwapFree)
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
			return vm["pswpout"], vm["oom_kill"], len(vm) > 0
		},
		ReadGTTUsed: func() (string, uint64, bool) {
			return readFirstDRMGTTUsed(sysDRMRoot)
		},
		OtherRenderHolders: func() []int {
			return DetectOtherRenderNodeHolders(procRoot, pid)
		},
	}
}

func readFirstDRMGTTUsed(sysDRMRoot string) (string, uint64, bool) {
	entries, err := os.ReadDir(sysDRMRoot)
	if err != nil {
		return "", 0, false
	}
	names := make([]string, 0, len(entries))
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), "card") && !strings.Contains(ent.Name(), "-") {
			names = append(names, ent.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		p := filepath.Join(sysDRMRoot, name, "device", "mem_info_gtt_used")
		b, err := boundedio.ReadFile(p, 4096)
		if err != nil {
			continue
		}
		v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			continue
		}
		return name, v, true
	}
	return "", 0, false
}

// ProcessFootprintSampler continuously records host RSS, adapter-wide GTT,
// MemAvailable, swap/OOM deltas, and render-node contention across a measured
// run (#143).
type ProcessFootprintSampler struct {
	interval time.Duration
	sources  FootprintSampleSources

	mu           sync.Mutex
	started      bool
	stopped      bool
	stopCh       chan struct{}
	doneCh       chan struct{}
	adapter      string
	samples      int
	haveBaseline bool
	gttBaseline  uint64
	gttPeak      uint64
	swapBaseline uint64
	haveSwapBase bool
	pswpBase     uint64
	oomBase      uint64
	haveVMBase   bool
	haveMemAvail bool
	memAvailMin  uint64
	swapDeltaMax uint64
	pswpDeltaMax uint64
	oomDeltaMax  uint64
	hostPeak     PeakHostCounters
	otherHolders map[int]struct{}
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
		interval:     interval,
		sources:      sources,
		otherHolders: make(map[int]struct{}),
	}
}

// CaptureBaseline records initial pre-phase GTT and system counters before load
// or measurement begins.
func (s *ProcessFootprintSampler) CaptureBaseline() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captureBaselineLocked()
}

func (s *ProcessFootprintSampler) captureBaselineLocked() {
	if s.haveBaseline {
		return
	}
	s.haveBaseline = true
	if s.sources.ReadGTTUsed != nil {
		if adapter, used, ok := s.sources.ReadGTTUsed(); ok {
			s.adapter = adapter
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
		s.captureBaselineLocked()
	}
	observed := s.sampleHostLocked()
	if s.sampleGTTLocked() {
		observed = true
	}
	s.sampleSystemLocked()
	if s.sources.OtherRenderHolders != nil {
		for _, pid := range s.sources.OtherRenderHolders() {
			s.otherHolders[pid] = struct{}{}
		}
	}
	if observed {
		s.samples++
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
	s.hostPeak.RSSAnonPeakBytes = max(s.hostPeak.RSSAnonPeakBytes, rss.RSSAnonBytes)
	s.hostPeak.RSSShmemPeakBytes = max(s.hostPeak.RSSShmemPeakBytes, rss.RSSShmemBytes)
	s.hostPeak.RSSFilePeakBytes = max(s.hostPeak.RSSFilePeakBytes, rss.RSSFileBytes)
	return true
}

func (s *ProcessFootprintSampler) sampleGTTLocked() bool {
	if s.sources.ReadGTTUsed == nil {
		return false
	}
	adapter, used, ok := s.sources.ReadGTTUsed()
	if !ok {
		return false
	}
	if s.adapter == "" {
		s.adapter = adapter
	}
	s.gttPeak = max(s.gttPeak, used)
	return true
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
		return
	}
	if !s.haveMemAvail || avail < s.memAvailMin {
		s.memAvailMin, s.haveMemAvail = avail, true
	}
	if s.haveSwapBase && swapUsed > s.swapBaseline {
		s.swapDeltaMax = max(s.swapDeltaMax, swapUsed-s.swapBaseline)
	}
}

func (s *ProcessFootprintSampler) sampleVMStatLocked() {
	if s.sources.ReadVMStat == nil || !s.haveVMBase {
		return
	}
	pswp, oom, ok := s.sources.ReadVMStat()
	if !ok {
		return
	}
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
	holders := make([]int, 0, len(s.otherHolders))
	for pid := range s.otherHolders {
		holders = append(holders, pid)
	}
	sort.Ints(holders)
	sys := SystemFootprint{
		MemAvailableMinBytes: s.memAvailMin,
		SwapUsedDeltaBytes:   s.swapDeltaMax,
		PswpoutDelta:         s.pswpDeltaMax,
		OOMKillDelta:         s.oomDeltaMax,
	}
	return BuildProcessFootprintReceipt(
		s.adapter,
		int(s.interval/time.Millisecond),
		s.samples,
		s.hostPeak,
		s.gttBaseline,
		s.gttPeak,
		sys,
		holders,
		false,
	)
}
