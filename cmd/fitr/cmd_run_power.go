package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
)

const powerSampleInterval = 500 * time.Millisecond

func (run *runExecution) startPowerTelemetry() {
	if !run.opts.powerTelemetry {
		return
	}
	probe := run.opts.powerProbe
	if probe == nil {
		probe = defaultPowerThermalProbe
	}
	run.powerSampler = device.NewPowerThermalSampler(powerSampleInterval, probe)
	run.powerSampler.Start(run.ctx)
}

func (run *runExecution) abortPowerTelemetry() {
	if run.powerSampler == nil {
		return
	}
	_, _ = run.powerSampler.Stop(0)
	run.powerSampler = nil
}

func (run *runExecution) finishPowerTelemetry() error {
	if run.powerSampler == nil {
		return nil
	}
	sampler := run.powerSampler
	run.powerSampler = nil
	receipt, err := sampler.Stop(verifiedCompletedTasks(run.result))
	if err != nil {
		return err
	}
	run.result.PowerThermal = &receipt
	return nil
}

func verifiedCompletedTasks(res *Result) int {
	if res == nil {
		return 0
	}
	total := 0
	for _, c := range res.Checks {
		if c.Outcome == eval.OutcomePass || (c.Outcome == "" && c.Pass) {
			total++
		}
	}
	for _, e := range res.CodeWrite {
		if e.Outcome == eval.OutcomePass {
			total++
		}
	}
	for _, e := range res.CodeFix {
		if e.Outcome == eval.OutcomePass {
			total++
		}
	}
	for _, t := range res.Tools {
		if t.Outcome == eval.OutcomePass {
			total++
		}
	}
	if res.Agentic != nil && res.Agentic.Outcome == eval.OutcomePass {
		total++
	}
	if res.ContextQuality != nil {
		total += res.ContextQuality.Report.Counts.Pass
	}
	return total
}

func defaultPowerThermalProbe(ctx context.Context) (device.PowerThermalSample, bool) {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if sample, ok := probeNvidiaSMIPowerThermal(probeCtx); ok {
		return sample, true
	}
	if runtime.GOOS == "linux" {
		return probeLinuxHwmonPowerThermal()
	}
	return device.PowerThermalSample{}, false
}

func probeNvidiaSMIPowerThermal(ctx context.Context) (device.PowerThermalSample, bool) {
	// Fixed literal arguments only; nvidia-smi emits read-only CSV metrics.
	cmd := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=power.draw,power.limit,temperature.gpu,clocks_event_reasons.hw_thermal_slowdown,clocks_event_reasons.hw_power_brake_slowdown",
		"--format=csv,noheader,nounits")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 || len(out) > 64*1024 {
		return device.PowerThermalSample{}, false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	now := time.Now().UTC()
	for _, line := range lines[:min(len(lines), 16)] {
		if sample, ok := device.ParseNvidiaSMICSV(strings.TrimSpace(line), now); ok {
			return sample, true
		}
	}
	return device.PowerThermalSample{}, false
}

func probeLinuxHwmonPowerThermal() (device.PowerThermalSample, bool) {
	dirs, err := filepath.Glob("/sys/class/hwmon/hwmon*")
	if err != nil || len(dirs) == 0 {
		return device.PowerThermalSample{}, false
	}
	slices.Sort(dirs)
	now := time.Now().UTC()
	for _, dir := range dirs[:min(len(dirs), 32)] {
		if sample, ok := device.ReadLinuxHwmonPowerThermal(dir, now); ok {
			return sample, true
		}
	}
	return device.PowerThermalSample{}, false
}
