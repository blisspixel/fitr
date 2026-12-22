package device

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseNvidiaSMICSV(t *testing.T) {
	ts := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	s, ok := ParseNvidiaSMICSV("185.50, 250.00, 68, Not Active, Active", ts)
	if !ok || s.Scope != PowerScopeAdapter || s.Source != "nvidia-smi" {
		t.Fatalf("valid nvidia-smi parse failed: ok=%v s=%+v", ok, s)
	}
	if s.PowerWatts == nil || *s.PowerWatts != 185.5 || s.PowerLimitWatts == nil || *s.PowerLimitWatts != 250 ||
		s.TemperatureC == nil || *s.TemperatureC != 68 || s.ThermalThrottle == nil || *s.ThermalThrottle ||
		s.PowerThrottle == nil || !*s.PowerThrottle {
		t.Fatalf("unexpected parsed nvidia-smi values: %+v", s)
	}

	partial, ok := ParseNvidiaSMICSV("[N/A], [Not Supported], 62, N/A, Not Active", ts)
	if !ok || partial.PowerWatts != nil || partial.PowerLimitWatts != nil || partial.TemperatureC == nil ||
		*partial.TemperatureC != 62 || partial.ThermalThrottle != nil || partial.PowerThrottle == nil || *partial.PowerThrottle {
		t.Fatalf("partial nvidia-smi coerced missing fields: ok=%v s=%+v", ok, partial)
	}

	for _, bad := range []string{
		"",
		"1,2,3",
		"-5.0, [N/A], [N/A], [N/A], [N/A]",
		"[N/A], 0, 999, [N/A], [N/A]",
		"NaN, Inf, -100, Unknown Error, Unknown Error",
	} {
		if got, ok := ParseNvidiaSMICSV(bad, ts); ok {
			t.Fatalf("accepted invalid nvidia-smi row %q -> %+v", bad, got)
		}
	}
}

func TestReadLinuxHwmonPowerThermal(t *testing.T) {
	ts := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	writeSensor := func(name, val string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(val+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeSensor("power1_average", "142500000")
	writeSensor("power1_cap", "220000000")
	writeSensor("temp1_input", "71500")

	s, ok := ReadLinuxHwmonPowerThermal(dir, ts)
	if !ok || s.Scope != PowerScopeAdapter || s.Source != "linux-hwmon" {
		t.Fatalf("hwmon read failed: ok=%v s=%+v", ok, s)
	}
	if s.PowerWatts == nil || math.Abs(*s.PowerWatts-142.5) > 1e-6 ||
		s.PowerLimitWatts == nil || math.Abs(*s.PowerLimitWatts-220) > 1e-6 ||
		s.TemperatureC == nil || math.Abs(*s.TemperatureC-71.5) > 1e-6 {
		t.Fatalf("unexpected hwmon values: %+v", s)
	}

	dirFallback := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirFallback, "power1_input"), []byte("85000000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fb, ok := ReadLinuxHwmonPowerThermal(dirFallback, ts)
	if !ok || fb.PowerWatts == nil || math.Abs(*fb.PowerWatts-85) > 1e-6 || fb.TemperatureC != nil {
		t.Fatalf("hwmon power1_input fallback failed: ok=%v s=%+v", ok, fb)
	}

	dirBad := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirBad, "power1_average"), []byte("not-a-number"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirBad, "power1_input"), []byte("85000000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadLinuxHwmonPowerThermal(dirBad, ts); ok {
		t.Fatal("malformed power1_average must not fall back to power1_input")
	}
}

func TestSelectLinuxHwmonPrefersGPUOverTempOnlySensors(t *testing.T) {
	ts := time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC)
	root := t.TempDir()
	mk := func(rel, name string, files map[string]string) string {
		dir := filepath.Join(root, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if name != "" {
			if err := os.WriteFile(filepath.Join(dir, "name"), []byte(name+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for k, v := range files {
			if err := os.WriteFile(filepath.Join(dir, k), []byte(v+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	nvme := mk("hwmon0", "nvme", map[string]string{"temp1_input": "42000"})
	acpitz := mk("hwmon1", "acpitz", map[string]string{"temp1_input": "48000"})
	gpuTempOnly := mk("hwmon2", "i915", map[string]string{"temp1_input": "59000"})
	amdgpu := mk("hwmon3", "amdgpu", map[string]string{"power1_average": "180000000", "temp1_input": "68000"})

	got, ok := SelectLinuxHwmonPowerThermal([]string{nvme, acpitz, gpuTempOnly, amdgpu}, ts)
	if !ok || got.PowerWatts == nil || *got.PowerWatts != 180 || got.TemperatureC == nil || *got.TemperatureC != 68 {
		t.Fatalf("expected amdgpu 180W/68C, got ok=%v sample=%+v", ok, got)
	}
	if _, ok := SelectLinuxHwmonPowerThermal([]string{nvme, acpitz}, ts); ok {
		t.Fatal("temp-only non-GPU hwmon directories must not be accepted as adapter telemetry")
	}
	if gpuOnly, ok := SelectLinuxHwmonPowerThermal([]string{nvme, gpuTempOnly}, ts); !ok || gpuOnly.TemperatureC == nil || *gpuOnly.TemperatureC != 59 {
		t.Fatalf("expected GPU temp-only fallback when no GPU power exists, got ok=%v sample=%+v", ok, gpuOnly)
	}
	otherPower := mk("hwmon4", "power_meter", map[string]string{"power1_input": "95000000"})
	if pow, ok := SelectLinuxHwmonPowerThermal([]string{nvme, otherPower}, ts); !ok || pow.PowerWatts == nil || *pow.PowerWatts != 95 {
		t.Fatalf("expected non-GPU power fallback when no GPU sensor exists, got ok=%v sample=%+v", ok, pow)
	}
}

func TestBuildPowerThermalReceiptTrapezoidAndFailClosed(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)
	p0, p1 := 100.0, 200.0
	temp0, temp1 := 55.0, 72.5
	samples := []PowerThermalSample{
		{ObservedAt: t0.Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, PowerWatts: &p0, TemperatureC: &temp0},
		{ObservedAt: t1.Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, PowerWatts: &p1, TemperatureC: &temp1},
	}

	complete, err := BuildPowerThermalReceipt(t0, t1, samples, 3)
	if err != nil || complete.Status != TelemetryStatusComplete {
		t.Fatalf("complete receipt err=%v status=%s", err, complete.Status)
	}
	if complete.EnergyJoules == nil || math.Abs(*complete.EnergyJoules-1500) > 1e-3 ||
		complete.MeanPowerWatts == nil || math.Abs(*complete.MeanPowerWatts-150) > 1e-3 ||
		complete.JoulesPerVerifiedTask == nil || math.Abs(*complete.JoulesPerVerifiedTask-500) > 1e-3 ||
		complete.DeltaTempC == nil || math.Abs(*complete.DeltaTempC-17.5) > 1e-3 {
		t.Fatalf("unexpected trapezoid metrics: %+v", complete)
	}

	zeroTasks, err := BuildPowerThermalReceipt(t0, t1, samples, 0)
	if err != nil || zeroTasks.JoulesPerVerifiedTask != nil {
		t.Fatalf("zero verified tasks must keep JoulesPerVerifiedTask nil: %+v err=%v", zeroTasks, err)
	}

	dropout := []PowerThermalSample{
		samples[0],
		{ObservedAt: t0.Add(5 * time.Second).Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, TemperatureC: &temp1},
		samples[1],
	}
	partial, err := BuildPowerThermalReceipt(t0, t1, dropout, 3)
	if err != nil || partial.Status != TelemetryStatusPartial || partial.EnergyJoules != nil || partial.EnergyWh != nil || partial.JoulesPerVerifiedTask != nil {
		t.Fatalf("dropout must yield partial with nil energy: %+v err=%v", partial, err)
	}

	unavail, err := BuildPowerThermalReceipt(t0, t1, nil, 1)
	if err != nil || unavail.Status != TelemetryStatusUnavailable || unavail.EnergyJoules != nil || unavail.JoulesPerVerifiedTask != nil {
		t.Fatalf("empty samples must yield unavailable: %+v err=%v", unavail, err)
	}

	negPower := -1.0
	if _, err := BuildPowerThermalReceipt(t0, t1, []PowerThermalSample{{
		ObservedAt: t0.Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, PowerWatts: &negPower,
	}}, 1); err == nil {
		t.Fatal("accepted negative power reading")
	}
}

func TestPowerThermalSamplerLifecycle(t *testing.T) {
	var seq atomic.Int32
	sampler := NewPowerThermalSampler(50*time.Millisecond, func(context.Context) (PowerThermalSample, bool) {
		n := seq.Add(1)
		line := "120.0, 250.0, 60, Not Active, Not Active"
		if n > 1 {
			line = "120.0, 250.0, 65, Active, Not Active"
		}
		return ParseNvidiaSMICSV(line, time.Now().UTC())
	})
	sampler.Start(context.Background())
	time.Sleep(130 * time.Millisecond)
	rec, err := sampler.Stop(2)
	if err != nil || rec.Status != TelemetryStatusComplete || rec.SampleCount < 2 || !rec.ThermalThrottleObserved ||
		rec.EnergyJoules == nil || rec.JoulesPerVerifiedTask == nil {
		t.Fatalf("sampler receipt = %+v err=%v", rec, err)
	}
}

func FuzzParsePowerThermalInputs(f *testing.F) {
	f.Add("180.5, 250.0, 72, Not Active, Not Active", "180500000\n", 1e-6)
	f.Add("[N/A], [Not Supported], 60, Active, Unknown Error", "-15000", 1e-3)
	f.Fuzz(func(t *testing.T, smiLine, hwmonText string, scale float64) {
		if len(smiLine) > 4096 || len(hwmonText) > 4096 {
			return
		}
		if s, ok := ParseNvidiaSMICSV(smiLine, time.Unix(1700000000, 0).UTC()); ok {
			if err := validateSampleNumbers(s); err != nil {
				t.Fatalf("accepted invalid nvidia-smi sample %+v: %v", s, err)
			}
		}
		_, _ = ParseLinuxHwmonMicroValue([]byte(hwmonText), scale)
	})
}

func TestPowerThermalReceiptValidateRejectsTampering(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)
	p0, p1 := 100.0, 200.0
	valid, err := BuildPowerThermalReceipt(t0, t1, []PowerThermalSample{
		{ObservedAt: t0.Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, PowerWatts: &p0},
		{ObservedAt: t1.Format(time.RFC3339Nano), Source: "nvidia-smi", Scope: PowerScopeAdapter, PowerWatts: &p1},
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid receipt failed Validate(): %v", err)
	}

	e := 150.0
	perTask := 75.0
	cases := []struct {
		name   string
		mutate func(*PowerThermalReceipt)
	}{
		{"wrong_schema", func(r *PowerThermalReceipt) { r.Schema = "wrong" }},
		{"partial_with_energy", func(r *PowerThermalReceipt) { r.Status = TelemetryStatusPartial }},
		{"zero_tasks_with_joules_per_task", func(r *PowerThermalReceipt) { r.VerifiedTasksCompleted = 0 }},
		{"unavailable_with_samples", func(r *PowerThermalReceipt) { r.Status = TelemetryStatusUnavailable; r.EnergyJoules = &e }},
		{"nan_joules", func(r *PowerThermalReceipt) { bad := math.NaN(); r.EnergyJoules = &bad }},
		{"bad_scope", func(r *PowerThermalReceipt) { r.Scope = "other" }},
		{"mismatched_temp_counts", func(r *PowerThermalReceipt) { r.TemperatureSampleCount = 1 }},
		{"unavail_per_task", func(r *PowerThermalReceipt) {
			r.Status = TelemetryStatusPartial
			r.EnergyJoules = nil
			r.EnergyWh = nil
			r.MeanPowerWatts = nil
			r.JoulesPerVerifiedTask = &perTask
		}},
	}
	for _, tc := range cases {
		c := valid
		tc.mutate(&c)
		if err := c.Validate(); err == nil {
			t.Fatalf("%s: Validate() accepted invalid receipt", tc.name)
		}
	}
}

func TestPowerThermalSamplerImmediateStopHandlesCoarseClocks(t *testing.T) {
	s := NewPowerThermalSampler(50*time.Millisecond, func(context.Context) (PowerThermalSample, bool) {
		w := 55.0
		return PowerThermalSample{
			ObservedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Source:     "mock-smi",
			Scope:      PowerScopeAdapter,
			PowerWatts: &w,
		}, true
	})
	s.Start(t.Context())
	receipt, err := s.Stop(4)
	if err != nil {
		t.Fatalf("immediate Start+Stop failed: %v", err)
	}
	if err := receipt.Validate(); err != nil {
		t.Fatalf("immediate receipt invalid: %v", err)
	}
}

func TestBuildPowerThermalReceiptSubMillisecondWindow(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	empty, err := BuildPowerThermalReceipt(t0, t0.Add(10*time.Microsecond), nil, 0)
	if err != nil {
		t.Fatalf("empty sub-50us receipt build error: %v", err)
	}
	if err := empty.Validate(); err != nil {
		t.Fatalf("empty sub-50us receipt failed Validate(): %v", err)
	}
	w := 90.0
	pop, err := BuildPowerThermalReceipt(t0, t0.Add(10*time.Microsecond), []PowerThermalSample{
		{ObservedAt: t0.Format(time.RFC3339Nano), Source: "mock", Scope: PowerScopeAdapter, PowerWatts: &w},
	}, 0)
	if err != nil {
		t.Fatalf("populated sub-50us receipt build error: %v", err)
	}
	if err := pop.Validate(); err != nil {
		t.Fatalf("populated sub-50us receipt failed Validate(): %v", err)
	}
}
