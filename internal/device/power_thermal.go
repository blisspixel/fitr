package device

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blisspixel/fitr/internal/boundedio"
)

const (
	// PowerThermalReceiptSchema identifies an optional read-only power and
	// thermal observation receipt scoped to one inference measurement window.
	PowerThermalReceiptSchema = "fitr.device.power-thermal.v1"

	PowerScopeAdapter = "adapter"
	PowerScopeSystem  = "system"

	TelemetryStatusComplete    = "complete"
	TelemetryStatusPartial     = "partial"
	TelemetryStatusUnavailable = "unavailable"

	maxPowerThermalSamples     = 10000
	defaultPowerSampleInterval = 500 * time.Millisecond
	minPowerSampleInterval     = 50 * time.Millisecond
	maxPowerSampleInterval     = 10 * time.Second

	maxPlausibleWatts  = 5000.0
	minPlausibleTempC  = -40.0
	maxPlausibleTempC  = 150.0
	maxHwmonFileBytes  = 4096
	nvidiaSMICSVFields = 5
)

// PowerThermalSample records one timestamped read-only sensor sample. Absent,
// unsupported, or malformed sensor readings stay nil rather than coercing to 0.
type PowerThermalSample struct {
	ObservedAt      string   `json:"observed_at"`
	Source          string   `json:"source"`
	Scope           string   `json:"scope"`
	PowerWatts      *float64 `json:"power_watts,omitempty"`
	PowerLimitWatts *float64 `json:"power_limit_watts,omitempty"`
	TemperatureC    *float64 `json:"temperature_c,omitempty"`
	ThermalThrottle *bool    `json:"thermal_throttle,omitempty"`
	PowerThrottle   *bool    `json:"power_throttle,omitempty"`
}

// PowerThermalReceipt summarizes bounded read-only power and thermal
// observations over one run window. Energy and JoulesPerVerifiedTask are only
// derived when power sampling covers the full window and independently
// verified tasks completed (> 0).
type PowerThermalReceipt struct {
	Schema                  string   `json:"schema"`
	Scope                   string   `json:"scope,omitempty"`
	Source                  string   `json:"source,omitempty"`
	Status                  string   `json:"status"`
	WindowStart             string   `json:"window_start"`
	WindowEnd               string   `json:"window_end"`
	DurationSeconds         float64  `json:"duration_seconds"`
	SampleCount             int      `json:"sample_count"`
	PowerSampleCount        int      `json:"power_sample_count"`
	TemperatureSampleCount  int      `json:"temperature_sample_count"`
	MeanPowerWatts          *float64 `json:"mean_power_watts,omitempty"`
	PeakPowerWatts          *float64 `json:"peak_power_watts,omitempty"`
	StartTempC              *float64 `json:"start_temp_c,omitempty"`
	PeakTempC               *float64 `json:"peak_temp_c,omitempty"`
	EndTempC                *float64 `json:"end_temp_c,omitempty"`
	DeltaTempC              *float64 `json:"delta_temp_c,omitempty"`
	ThermalThrottleObserved bool     `json:"thermal_throttle_observed,omitempty"`
	PowerThrottleObserved   bool     `json:"power_throttle_observed,omitempty"`
	EnergyJoules            *float64 `json:"energy_joules,omitempty"`
	EnergyWh                *float64 `json:"energy_wh,omitempty"`
	VerifiedTasksCompleted  int      `json:"verified_tasks_completed,omitempty"`
	JoulesPerVerifiedTask   *float64 `json:"joules_per_verified_task,omitempty"`
	Reason                  string   `json:"reason,omitempty"`
}

// ParseNvidiaSMICSV parses one noheader,nounits line from
// nvidia-smi --query-gpu=power.draw,power.limit,temperature.gpu,
// clocks_event_reasons.hw_thermal_slowdown,clocks_event_reasons.hw_power_brake_slowdown.
func ParseNvidiaSMICSV(line string, observedAt time.Time) (PowerThermalSample, bool) {
	if observedAt.IsZero() || strings.ContainsAny(line, "\r\n") {
		return PowerThermalSample{}, false
	}
	parts := strings.Split(strings.TrimSpace(line), ",")
	if len(parts) != nvidiaSMICSVFields {
		return PowerThermalSample{}, false
	}
	sample := PowerThermalSample{
		ObservedAt:      observedAt.UTC().Format(time.RFC3339Nano),
		Source:          "nvidia-smi",
		Scope:           PowerScopeAdapter,
		PowerWatts:      parseBoundedDecimalFloat(parts[0], 0, maxPlausibleWatts, true),
		PowerLimitWatts: parseBoundedDecimalFloat(parts[1], 0, maxPlausibleWatts, false),
		TemperatureC:    parseBoundedDecimalFloat(parts[2], minPlausibleTempC, maxPlausibleTempC, true),
		ThermalThrottle: parseNvidiaThrottleFlag(parts[3]),
		PowerThrottle:   parseNvidiaThrottleFlag(parts[4]),
	}
	if !sampleHasAnyObservation(sample) {
		return PowerThermalSample{}, false
	}
	return sample, true
}

func parseBoundedDecimalFloat(raw string, minVal, maxVal float64, allowZero bool) *float64 {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "[") || strings.EqualFold(s, "n/a") || strings.ContainsAny(s, "_eExXpPnNiI") {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v > maxVal {
		return nil
	}
	if v < minVal || (!allowZero && v <= minVal) {
		return nil
	}
	return &v
}

func parseNvidiaThrottleFlag(raw string) *bool {
	switch strings.TrimSpace(raw) {
	case "Active":
		v := true
		return &v
	case "Not Active":
		v := false
		return &v
	default:
		return nil
	}
}

// ParseLinuxHwmonMicroValue parses one strict base-10 sysfs integer file
// scaled to SI units (e.g. 1e-6 for microwatts, 1e-3 for millidegrees C).
func ParseLinuxHwmonMicroValue(raw []byte, scale float64) (*float64, bool) {
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || strings.ContainsRune(s, '_') {
		return nil, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, false
	}
	v := float64(n) * scale
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, false
	}
	return &v, true
}

// ReadLinuxHwmonPowerThermal performs bounded reads of read-only hwmon files in
// hwmonDir without interpreting missing or unparseable sensors as zero.
func ReadLinuxHwmonPowerThermal(hwmonDir string, observedAt time.Time) (PowerThermalSample, bool) {
	if hwmonDir == "" || observedAt.IsZero() {
		return PowerThermalSample{}, false
	}
	sample := PowerThermalSample{
		ObservedAt:      observedAt.UTC().Format(time.RFC3339Nano),
		Source:          "linux-hwmon",
		Scope:           PowerScopeAdapter,
		PowerWatts:      readHwmonPower(hwmonDir),
		PowerLimitWatts: readHwmonBoundedValue(hwmonDir, "power1_cap", 1e-6, 0, maxPlausibleWatts, false),
		TemperatureC:    readHwmonBoundedValue(hwmonDir, "temp1_input", 1e-3, minPlausibleTempC, maxPlausibleTempC, true),
	}
	if !sampleHasAnyObservation(sample) {
		return PowerThermalSample{}, false
	}
	return sample, true
}

// SelectLinuxHwmonPowerThermal picks the most relevant GPU/adapter hwmon
// directory from candidate paths, preferring GPU drivers with power counters
// and never treating temp-only non-GPU sensors (nvme, acpitz, Wi-Fi) as GPU
// adapter telemetry.
func SelectLinuxHwmonPowerThermal(dirs []string, observedAt time.Time) (PowerThermalSample, bool) {
	if observedAt.IsZero() {
		return PowerThermalSample{}, false
	}
	var (
		gpuTempOnly   PowerThermalSample
		hasGPUTemp    bool
		otherPower    PowerThermalSample
		hasOtherPower bool
	)
	for _, dir := range dirs {
		sample, ok := ReadLinuxHwmonPowerThermal(dir, observedAt)
		if !ok {
			continue
		}
		isGPU := isLinuxGPUHwmonName(readLinuxHwmonName(dir))
		if isGPU && sample.PowerWatts != nil {
			return sample, true
		}
		if isGPU && !hasGPUTemp {
			gpuTempOnly, hasGPUTemp = sample, true
		} else if !isGPU && sample.PowerWatts != nil && !hasOtherPower {
			otherPower, hasOtherPower = sample, true
		}
	}
	if hasGPUTemp {
		return gpuTempOnly, true
	}
	if hasOtherPower {
		return otherPower, true
	}
	return PowerThermalSample{}, false
}

func readLinuxHwmonName(dir string) string {
	b, err := boundedio.ReadFile(filepath.Join(dir, "name"), 128)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(b)))
}

func isLinuxGPUHwmonName(name string) bool {
	switch name {
	case "amdgpu", "nouveau", "radeon", "xe", "i915":
		return true
	default:
		return false
	}
}

func readHwmonPower(dir string) *float64 {
	b, err := boundedio.ReadFile(filepath.Join(dir, "power1_average"), maxHwmonFileBytes)
	if err == nil {
		return parseHwmonBoundedBytes(b, 1e-6, 0, maxPlausibleWatts, true)
	}
	if errors.Is(err, os.ErrNotExist) {
		return readHwmonBoundedValue(dir, "power1_input", 1e-6, 0, maxPlausibleWatts, true)
	}
	return nil
}

func readHwmonBoundedValue(dir, name string, scale, minVal, maxVal float64, allowZero bool) *float64 {
	b, err := boundedio.ReadFile(filepath.Join(dir, name), maxHwmonFileBytes)
	if err != nil {
		return nil
	}
	return parseHwmonBoundedBytes(b, scale, minVal, maxVal, allowZero)
}

func parseHwmonBoundedBytes(b []byte, scale, minVal, maxVal float64, allowZero bool) *float64 {
	v, ok := ParseLinuxHwmonMicroValue(b, scale)
	if !ok || *v > maxVal || *v < minVal || (!allowZero && *v <= minVal) {
		return nil
	}
	return v
}

func sampleHasAnyObservation(s PowerThermalSample) bool {
	return s.PowerWatts != nil || s.PowerLimitWatts != nil || s.TemperatureC != nil ||
		s.ThermalThrottle != nil || s.PowerThrottle != nil
}

// BuildPowerThermalReceipt validates timestamped samples and integrates energy
// over complete power trajectories, leaving missing coverage partial.
func BuildPowerThermalReceipt(windowStart, windowEnd time.Time, samples []PowerThermalSample, verifiedTasks int) (PowerThermalReceipt, error) {
	if !windowEnd.After(windowStart) {
		return PowerThermalReceipt{}, errors.New("power-thermal window end must follow start")
	}
	if verifiedTasks < 0 {
		return PowerThermalReceipt{}, errors.New("verified task count cannot be negative")
	}
	if len(samples) > maxPowerThermalSamples {
		return PowerThermalReceipt{}, fmt.Errorf("power-thermal sample count %d exceeds %d", len(samples), maxPowerThermalSamples)
	}
	startUTC, endUTC := windowStart.UTC(), windowEnd.UTC()
	durSec := endUTC.Sub(startUTC).Seconds()
	if len(samples) == 0 {
		return PowerThermalReceipt{
			Schema: PowerThermalReceiptSchema, Status: TelemetryStatusUnavailable,
			WindowStart: startUTC.Format(time.RFC3339Nano), WindowEnd: endUTC.Format(time.RFC3339Nano),
			DurationSeconds: roundedDurationSeconds(durSec), VerifiedTasksCompleted: verifiedTasks,
			Reason: "no telemetry samples collected",
		}, nil
	}
	times, err := validatePowerThermalSamples(samples, startUTC, endUTC)
	if err != nil {
		return PowerThermalReceipt{}, err
	}
	return aggregatePowerThermalReceipt(startUTC, endUTC, durSec, samples, times, verifiedTasks), nil
}

func validatePowerThermalSamples(samples []PowerThermalSample, windowStart, windowEnd time.Time) ([]time.Time, error) {
	times := make([]time.Time, len(samples))
	scope, source := samples[0].Scope, samples[0].Source
	if scope != PowerScopeAdapter && scope != PowerScopeSystem {
		return nil, fmt.Errorf("unsupported telemetry scope %q", scope)
	}
	if strings.TrimSpace(source) == "" {
		return nil, errors.New("telemetry source cannot be empty")
	}
	for i, s := range samples {
		if s.Scope != scope || s.Source != source {
			return nil, errors.New("telemetry samples must share one scope and source")
		}
		ts, err := time.Parse(time.RFC3339Nano, s.ObservedAt)
		if err != nil {
			return nil, fmt.Errorf("sample %d timestamp: %w", i, err)
		}
		if ts.Before(windowStart) || ts.After(windowEnd) || (i > 0 && ts.Before(times[i-1])) {
			return nil, fmt.Errorf("sample %d timestamp out of window order", i)
		}
		if err := validateSampleNumbers(s); err != nil {
			return nil, fmt.Errorf("sample %d: %w", i, err)
		}
		times[i] = ts
	}
	return times, nil
}

func validateSampleNumbers(s PowerThermalSample) error {
	if s.PowerWatts != nil && (math.IsNaN(*s.PowerWatts) || math.IsInf(*s.PowerWatts, 0) || *s.PowerWatts < 0 || *s.PowerWatts > maxPlausibleWatts) {
		return errors.New("power_watts out of range")
	}
	if s.PowerLimitWatts != nil && (math.IsNaN(*s.PowerLimitWatts) || math.IsInf(*s.PowerLimitWatts, 0) || *s.PowerLimitWatts <= 0 || *s.PowerLimitWatts > maxPlausibleWatts) {
		return errors.New("power_limit_watts out of range")
	}
	if s.TemperatureC != nil && (math.IsNaN(*s.TemperatureC) || math.IsInf(*s.TemperatureC, 0) || *s.TemperatureC < minPlausibleTempC || *s.TemperatureC > maxPlausibleTempC) {
		return errors.New("temperature_c out of range")
	}
	return nil
}

func aggregatePowerThermalReceipt(
	startUTC, endUTC time.Time, durSec float64, samples []PowerThermalSample, times []time.Time, verifiedTasks int,
) PowerThermalReceipt {
	receipt := PowerThermalReceipt{
		Schema: PowerThermalReceiptSchema, Scope: samples[0].Scope, Source: samples[0].Source,
		WindowStart: startUTC.Format(time.RFC3339Nano), WindowEnd: endUTC.Format(time.RFC3339Nano),
		DurationSeconds: roundedDurationSeconds(durSec), SampleCount: len(samples),
		VerifiedTasksCompleted: verifiedTasks,
	}
	populateThermalStats(&receipt, samples)
	populatePowerAndEnergy(&receipt, startUTC, endUTC, samples, times, verifiedTasks)
	return receipt
}

func roundedDurationSeconds(durSec float64) float64 {
	r := roundMetric(durSec, 4)
	if r <= 0 {
		return 0.0001
	}
	return r
}

func populateThermalStats(receipt *PowerThermalReceipt, samples []PowerThermalSample) {
	var peakPower float64
	hasPeakPower := false
	for _, s := range samples {
		if s.ThermalThrottle != nil && *s.ThermalThrottle {
			receipt.ThermalThrottleObserved = true
		}
		if s.PowerThrottle != nil && *s.PowerThrottle {
			receipt.PowerThrottleObserved = true
		}
		if s.PowerWatts != nil {
			receipt.PowerSampleCount++
			if !hasPeakPower || *s.PowerWatts > peakPower {
				peakPower, hasPeakPower = *s.PowerWatts, true
			}
		}
		if s.TemperatureC != nil {
			recordTempSample(receipt, *s.TemperatureC)
		}
	}
	if hasPeakPower {
		v := roundMetric(peakPower, 3)
		receipt.PeakPowerWatts = &v
	}
	if receipt.StartTempC != nil && receipt.EndTempC != nil {
		d := roundMetric(*receipt.EndTempC-*receipt.StartTempC, 3)
		receipt.DeltaTempC = &d
	}
}

func recordTempSample(receipt *PowerThermalReceipt, temp float64) {
	v := roundMetric(temp, 3)
	receipt.TemperatureSampleCount++
	if receipt.StartTempC == nil {
		receipt.StartTempC = &v
	}
	if receipt.PeakTempC == nil || v > *receipt.PeakTempC {
		p := v
		receipt.PeakTempC = &p
	}
	e := v
	receipt.EndTempC = &e
}

func populatePowerAndEnergy(
	receipt *PowerThermalReceipt, startUTC, endUTC time.Time, samples []PowerThermalSample, times []time.Time, verifiedTasks int,
) {
	if reason := powerCoverageGapReason(startUTC, endUTC, samples, times); reason != "" {
		receipt.Status = TelemetryStatusPartial
		receipt.Reason = reason
		return
	}
	coveredDur := times[len(times)-1].Sub(times[0]).Seconds()
	var energyJ float64
	for i := range len(samples) - 1 {
		dt := times[i+1].Sub(times[i]).Seconds()
		energyJ += 0.5 * (*samples[i].PowerWatts + *samples[i+1].PowerWatts) * dt
	}
	eJ := roundMetric(energyJ, 3)
	eWh := roundMetric(energyJ/3600.0, 6)
	meanW := roundMetric(energyJ/coveredDur, 3)
	receipt.Status = TelemetryStatusComplete
	receipt.EnergyJoules = &eJ
	receipt.EnergyWh = &eWh
	receipt.MeanPowerWatts = &meanW
	if verifiedTasks > 0 {
		perTask := roundMetric(energyJ/float64(verifiedTasks), 3)
		receipt.JoulesPerVerifiedTask = &perTask
	}
}

func powerCoverageGapReason(startUTC, endUTC time.Time, samples []PowerThermalSample, times []time.Time) string {
	if len(samples) < 2 {
		return "fewer than 2 telemetry samples"
	}
	for _, s := range samples {
		if s.PowerWatts == nil {
			return "missing power reading in sample"
		}
	}
	dur := endUTC.Sub(startUTC)
	edgeTol := max(2*time.Second, dur/10)
	if times[0].Sub(startUTC) > edgeTol || endUTC.Sub(times[len(times)-1]) > edgeTol {
		return "power samples do not cover window boundaries"
	}
	if times[len(times)-1].Sub(times[0]) <= 0 {
		return "zero covered power duration"
	}
	return ""
}

func roundMetric(v float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	return math.Round(v*factor) / factor
}

// PowerThermalSampler collects bounded periodic power and thermal readings
// when an operator explicitly enables hardware telemetry for a run window.
type PowerThermalSampler struct {
	interval    time.Duration
	read        func(context.Context) (PowerThermalSample, bool)
	mu          sync.Mutex
	windowStart time.Time
	samples     []PowerThermalSample
	cancel      context.CancelFunc
	done        chan struct{}
	started     bool
}

// NewPowerThermalSampler constructs a bounded read-only telemetry sampler.
func NewPowerThermalSampler(interval time.Duration, read func(context.Context) (PowerThermalSample, bool)) *PowerThermalSampler {
	if interval <= 0 {
		interval = defaultPowerSampleInterval
	}
	if interval < minPowerSampleInterval {
		interval = minPowerSampleInterval
	}
	if interval > maxPowerSampleInterval {
		interval = maxPowerSampleInterval
	}
	return &PowerThermalSampler{interval: interval, read: read}
}

// Start opens the measurement window and records periodic telemetry until Stop.
func (s *PowerThermalSampler) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.read == nil {
		return
	}
	sCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.done = make(chan struct{})
	s.windowStart = time.Now().UTC()
	s.started = true
	if sample, ok := s.read(sCtx); ok {
		s.samples = append(s.samples, sample)
	}
	go s.runLoop(sCtx)
}

func (s *PowerThermalSampler) runLoop(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.captureOne(ctx, maxPowerThermalSamples-1)
		}
	}
}

func (s *PowerThermalSampler) captureOne(ctx context.Context, limit int) {
	s.mu.Lock()
	underCap := len(s.samples) < limit
	s.mu.Unlock()
	if !underCap {
		return
	}
	sample, ok := s.read(ctx)
	if !ok {
		return
	}
	s.mu.Lock()
	if len(s.samples) < limit {
		s.samples = append(s.samples, sample)
	}
	s.mu.Unlock()
}

// Stop terminates periodic sampling and returns the derived receipt.
func (s *PowerThermalSampler) Stop(verifiedTasks int) (PowerThermalReceipt, error) {
	s.mu.Lock()
	started, cancel, done, windowStart := s.started, s.cancel, s.done, s.windowStart
	s.started = false
	s.mu.Unlock()
	if !started {
		return PowerThermalReceipt{}, errors.New("power-thermal sampler was not started")
	}
	cancel()
	<-done
	s.captureOne(context.Background(), maxPowerThermalSamples)
	windowEnd := time.Now().UTC()
	s.mu.Lock()
	samples := append([]PowerThermalSample(nil), s.samples...)
	s.mu.Unlock()
	if windowEnd.Sub(windowStart) < time.Millisecond {
		windowEnd = windowStart.Add(time.Millisecond)
	}
	if len(samples) > 0 {
		if lastTS, err := time.Parse(time.RFC3339Nano, samples[len(samples)-1].ObservedAt); err == nil && !windowEnd.After(lastTS) {
			windowEnd = lastTS.Add(time.Millisecond)
		}
	}
	return BuildPowerThermalReceipt(windowStart, windowEnd, samples, verifiedTasks)
}

// Validate checks internal consistency, finite sensor bounds, window timestamps,
// and status-specific energy invariants of a PowerThermalReceipt.
func (r PowerThermalReceipt) Validate() error {
	if r.Schema != PowerThermalReceiptSchema {
		return fmt.Errorf("unsupported power-thermal schema %q", r.Schema)
	}
	if err := r.validateWindowAndCounts(); err != nil {
		return err
	}
	if err := r.validateStatusInvariants(); err != nil {
		return err
	}
	return r.validateNumericPointers()
}

func (r PowerThermalReceipt) validateWindowAndCounts() error {
	start, err := time.Parse(time.RFC3339Nano, r.WindowStart)
	if err != nil {
		return fmt.Errorf("power-thermal window_start: %w", err)
	}
	end, err := time.Parse(time.RFC3339Nano, r.WindowEnd)
	if err != nil {
		return fmt.Errorf("power-thermal window_end: %w", err)
	}
	if !end.After(start) {
		return errors.New("power-thermal window_end must follow window_start")
	}
	if math.IsNaN(r.DurationSeconds) || math.IsInf(r.DurationSeconds, 0) || r.DurationSeconds <= 0 {
		return errors.New("power-thermal duration_seconds must be positive and finite")
	}
	if r.SampleCount < 0 || r.SampleCount > maxPowerThermalSamples ||
		r.PowerSampleCount < 0 || r.PowerSampleCount > r.SampleCount ||
		r.TemperatureSampleCount < 0 || r.TemperatureSampleCount > r.SampleCount ||
		r.VerifiedTasksCompleted < 0 {
		return errors.New("power-thermal receipt counts are out of bounds")
	}
	if r.SampleCount > 0 && (r.Scope != PowerScopeAdapter && r.Scope != PowerScopeSystem || strings.TrimSpace(r.Source) == "") {
		return errors.New("power-thermal receipt with samples requires valid scope and source")
	}
	return nil
}

func (r PowerThermalReceipt) validateStatusInvariants() error {
	switch r.Status {
	case TelemetryStatusUnavailable:
		if err := r.validateUnavailableState(); err != nil {
			return err
		}
	case TelemetryStatusPartial:
		if r.SampleCount < 1 || anyPowerEnergySet(r.MeanPowerWatts, r.EnergyJoules, r.EnergyWh, r.JoulesPerVerifiedTask) {
			return errors.New("partial power-thermal receipt cannot claim complete energy metrics")
		}
	case TelemetryStatusComplete:
		if r.SampleCount < 2 || r.PowerSampleCount != r.SampleCount ||
			r.MeanPowerWatts == nil || r.EnergyJoules == nil || r.EnergyWh == nil {
			return errors.New("complete power-thermal receipt requires full power sample coverage and integrated energy")
		}
	default:
		return fmt.Errorf("unsupported power-thermal status %q", r.Status)
	}
	return r.validateTemperatureAndTaskCounts()
}

func (r PowerThermalReceipt) validateUnavailableState() error {
	hasMetrics := r.SampleCount != 0 || r.PowerSampleCount != 0 || r.TemperatureSampleCount != 0 ||
		r.ThermalThrottleObserved || r.PowerThrottleObserved || r.PeakPowerWatts != nil ||
		anyPowerEnergySet(r.MeanPowerWatts, r.EnergyJoules, r.EnergyWh, r.JoulesPerVerifiedTask) ||
		anyFloatSet(r.StartTempC, r.PeakTempC, r.EndTempC, r.DeltaTempC)
	if hasMetrics {
		return errors.New("unavailable power-thermal receipt cannot carry sample metrics")
	}
	return nil
}

func (r PowerThermalReceipt) validateTemperatureAndTaskCounts() error {
	if r.PowerSampleCount == 0 && r.PeakPowerWatts != nil {
		return errors.New("peak_power_watts set with zero power samples")
	}
	allTempsNil := !anyFloatSet(r.StartTempC, r.PeakTempC, r.EndTempC, r.DeltaTempC)
	allTempsSet := r.StartTempC != nil && r.PeakTempC != nil && r.EndTempC != nil && r.DeltaTempC != nil
	if (r.TemperatureSampleCount == 0 && !allTempsNil) || (r.TemperatureSampleCount > 0 && !allTempsSet) {
		return errors.New("temperature summary disagrees with temperature_sample_count")
	}
	if r.VerifiedTasksCompleted == 0 && r.JoulesPerVerifiedTask != nil {
		return errors.New("joules_per_verified_task requires verified_tasks_completed > 0")
	}
	return nil
}

func anyPowerEnergySet(meanW, eJ, eWh, perTask *float64) bool {
	return anyFloatSet(meanW, eJ, eWh, perTask)
}

func anyFloatSet(vals ...*float64) bool {
	for _, v := range vals {
		if v != nil {
			return true
		}
	}
	return false
}

func (r PowerThermalReceipt) validateNumericPointers() error {
	maxSpan := maxPlausibleTempC - minPlausibleTempC
	checks := []struct {
		name     string
		val      *float64
		min, max float64
	}{
		{"mean_power_watts", r.MeanPowerWatts, 0, maxPlausibleWatts},
		{"peak_power_watts", r.PeakPowerWatts, 0, maxPlausibleWatts},
		{"start_temp_c", r.StartTempC, minPlausibleTempC, maxPlausibleTempC},
		{"peak_temp_c", r.PeakTempC, minPlausibleTempC, maxPlausibleTempC},
		{"end_temp_c", r.EndTempC, minPlausibleTempC, maxPlausibleTempC},
		{"delta_temp_c", r.DeltaTempC, -maxSpan, maxSpan},
	}
	for _, c := range checks {
		if c.val != nil && (math.IsNaN(*c.val) || math.IsInf(*c.val, 0) || *c.val < c.min || *c.val > c.max) {
			return fmt.Errorf("power-thermal %s out of range", c.name)
		}
	}
	for _, pair := range []struct {
		name string
		val  *float64
	}{
		{"energy_joules", r.EnergyJoules},
		{"energy_wh", r.EnergyWh},
		{"joules_per_verified_task", r.JoulesPerVerifiedTask},
	} {
		if pair.val != nil && (math.IsNaN(*pair.val) || math.IsInf(*pair.val, 0) || *pair.val < 0) {
			return fmt.Errorf("power-thermal %s must be non-negative and finite", pair.name)
		}
	}
	return nil
}
