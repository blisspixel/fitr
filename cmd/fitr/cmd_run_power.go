package main

import (
	"bytes"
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

type cappedBuffer struct {
	max      int
	buf      bytes.Buffer
	overflow bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if rem := c.max - c.buf.Len(); rem > 0 {
		if len(p) <= rem {
			_, _ = c.buf.Write(p)
			return len(p), nil
		}
		_, _ = c.buf.Write(p[:rem])
	}
	c.overflow = true
	return len(p), nil
}

func probeNvidiaSMIPowerThermal(ctx context.Context) (device.PowerThermalSample, bool) {
	// Fixed literal arguments only; nvidia-smi emits read-only CSV metrics.
	cmd := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=power.draw,power.limit,temperature.gpu,clocks_event_reasons.hw_thermal_slowdown,clocks_event_reasons.hw_power_brake_slowdown",
		"--format=csv,noheader,nounits")
	buf := cappedBuffer{max: 64 * 1024}
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil || buf.overflow || buf.buf.Len() == 0 {
		return device.PowerThermalSample{}, false
	}
	lines := strings.Split(strings.TrimSpace(buf.buf.String()), "\n")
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
	return probeLinuxHwmonDirs(dirs[:min(len(dirs), 32)], time.Now().UTC())
}

func probeLinuxHwmonDirs(dirs []string, now time.Time) (device.PowerThermalSample, bool) {
	return device.SelectLinuxHwmonPowerThermal(dirs, now)
}
