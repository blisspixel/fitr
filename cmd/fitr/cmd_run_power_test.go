package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/contextquality"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
)

func TestParseRunCommandPowerTelemetryFlag(t *testing.T) {
	defCmd, code, ok := parseRunCommand([]string{"qwen3:8b"}, nil)
	if !ok || code != exitOK || defCmd.powerTelemetry {
		t.Fatalf("default parseRunCommand = %+v code=%d ok=%v", defCmd, code, ok)
	}
	optCmd, code, ok := parseRunCommand([]string{"qwen3:8b", "--power-telemetry"}, nil)
	if !ok || code != exitOK || !optCmd.powerTelemetry {
		t.Fatalf("--power-telemetry parseRunCommand = %+v code=%d ok=%v", optCmd, code, ok)
	}
}

func TestVerifiedCompletedTasksExcludesInconclusiveSkippedAndFailed(t *testing.T) {
	if verifiedCompletedTasks(nil) != 0 {
		t.Fatal("nil result must report 0 verified tasks")
	}
	res := &Result{
		Checks: []eval.CheckOutcome{
			{TaskID: "c1", Outcome: eval.OutcomePass, Pass: true},
			{TaskID: "c2", Outcome: eval.OutcomeFail},
			{TaskID: "c3", Outcome: eval.OutcomeError},
			{TaskID: "c4", Pass: true}, // legacy outcome empty
		},
		CodeWrite: []eval.ExecResult{
			{Outcome: eval.OutcomePass},
			{Outcome: eval.OutcomeInconclusive, Pass: true}, // unsafe exec must stay excluded
			{Outcome: eval.OutcomeSkipped},
		},
		CodeFix: []eval.ExecResult{{Outcome: eval.OutcomePass}},
		Tools:   []eval.ToolLoopResult{{Outcome: eval.OutcomePass}, {Outcome: eval.OutcomeFail}},
		Agentic: &eval.ToolLoopResult{Outcome: eval.OutcomePass},
		ContextQuality: &record.ContextQuality{
			Report: contextquality.Report{Counts: contextquality.Counts{Pass: 3, Fail: 1}},
		},
	}
	if got := verifiedCompletedTasks(res); got != 9 {
		t.Fatalf("verifiedCompletedTasks = %d, want 9", got)
	}
}

type powerProbeBackend struct {
	*runIntegrationBackend
	delay time.Duration
}

func (b *powerProbeBackend) Generate(ctx context.Context, model, prompt string, s ollama.Sampling) (string, ollama.Metrics, error) {
	if b.delay > 0 {
		time.Sleep(b.delay)
	}
	if b.generateCalls == 0 {
		b.generateCalls++
		return `{"ok":true}`, ollama.Metrics{DecodeTPS: 25, PrefillTPS: 120, TTFTSeconds: 0.1}, nil
	}
	return b.runIntegrationBackend.Generate(ctx, model, prompt, s)
}

func TestExecutePowerTelemetryOmittedAndUnavailable(t *testing.T) {
	t.Run("omitted stays nil", func(t *testing.T) {
		backend := &runIntegrationBackend{digest: integrationDigest(), effectiveCtx: eval.NumCtx}
		display := render.New("none")
		defer display.Close()
		res, err := execute(context.Background(), backend, "model", runOpts{
			level: "quick", profile: "default", reps: 1, checksReps: 1,
		}, display)
		if err != nil {
			t.Fatal(err)
		}
		if res.PowerThermal != nil {
			t.Fatalf("expected nil PowerThermal when opted out, got %+v", res.PowerThermal)
		}
	})

	t.Run("unavailable sensor fails closed without zero coercion", func(t *testing.T) {
		backend := &runIntegrationBackend{digest: integrationDigest(), effectiveCtx: eval.NumCtx}
		display := render.New("none")
		defer display.Close()
		res, err := execute(context.Background(), backend, "model", runOpts{
			level: "quick", profile: "default", reps: 1, checksReps: 1,
			powerTelemetry: true,
			powerProbe:     func(context.Context) (device.PowerThermalSample, bool) { return device.PowerThermalSample{}, false },
		}, display)
		if err != nil {
			t.Fatal(err)
		}
		if res.PowerThermal == nil || res.PowerThermal.Status != device.TelemetryStatusUnavailable ||
			res.PowerThermal.EnergyJoules != nil || res.PowerThermal.JoulesPerVerifiedTask != nil {
			t.Fatalf("unavailable probe produced invalid receipt: %+v", res.PowerThermal)
		}
		if err := res.ValidateEvidenceContract(); err != nil {
			t.Fatalf("evidence contract rejected unavailable receipt: %v", err)
		}
	})
}

func TestExecutePowerTelemetryCompleteAndAnalysisProjection(t *testing.T) {
	backend := &powerProbeBackend{
		runIntegrationBackend: &runIntegrationBackend{digest: integrationDigest(), effectiveCtx: eval.NumCtx},
		delay:                 25 * time.Millisecond,
	}
	display := render.New("none")
	defer display.Close()
	var n atomic.Int64
	res, err := execute(context.Background(), backend, "model", runOpts{
		level: "quick", profile: "default", reps: 1, checksReps: 1,
		powerTelemetry: true,
		powerProbe: func(context.Context) (device.PowerThermalSample, bool) {
			step := n.Add(1)
			watts := 140.0
			temp := 60.0 + float64(step)*2.0
			return device.PowerThermalSample{
				ObservedAt:   time.Now().UTC().Format(time.RFC3339Nano),
				Source:       "mock-smi",
				Scope:        device.PowerScopeAdapter,
				PowerWatts:   &watts,
				TemperatureC: &temp,
			}, true
		},
	}, display)
	if err != nil {
		t.Fatal(err)
	}
	if res.PowerThermal == nil || res.PowerThermal.Status != device.TelemetryStatusComplete ||
		res.PowerThermal.EnergyJoules == nil || *res.PowerThermal.EnergyJoules <= 0 ||
		res.PowerThermal.JoulesPerVerifiedTask != nil { // quick level executes no scored tasks
		t.Fatalf("unexpected complete receipt: %+v", res.PowerThermal)
	}
	if err := res.ValidateEvidenceContract(); err != nil {
		t.Fatalf("evidence contract = %v", err)
	}
	report, err := analysis.FromRecord(res)
	if err != nil || report.PowerThermal == nil || report.PowerThermal.EnergyJoules == nil {
		t.Fatalf("analysis projection omitted PowerThermal (err=%v): %+v", err, report)
	}
	raw, err := json.Marshal(res)
	if err != nil || !strings.Contains(string(raw), `"power_thermal"`) {
		t.Fatalf("expected power_thermal in JSON result: err=%v", err)
	}
}

func TestFinishPowerTelemetryComputesJoulesPerVerifiedTask(t *testing.T) {
	var n atomic.Int64
	sampler := device.NewPowerThermalSampler(50*time.Millisecond, func(context.Context) (device.PowerThermalSample, bool) {
		step := n.Add(1)
		watts := 100.0
		temp := 50.0 + float64(step)
		return device.PowerThermalSample{
			ObservedAt:   time.Now().UTC().Format(time.RFC3339Nano),
			Source:       "mock-smi",
			Scope:        device.PowerScopeAdapter,
			PowerWatts:   &watts,
			TemperatureC: &temp,
		}, true
	})
	run := &runExecution{
		powerSampler: sampler,
		result: &Result{
			Checks: []eval.CheckOutcome{
				{TaskID: "a", Outcome: eval.OutcomePass, Pass: true},
				{TaskID: "b", Outcome: eval.OutcomePass, Pass: true},
				{TaskID: "c", Outcome: eval.OutcomeFail},
			},
		},
	}
	sampler.Start(t.Context())
	time.Sleep(30 * time.Millisecond)
	if err := run.finishPowerTelemetry(); err != nil {
		t.Fatal(err)
	}
	pt := run.result.PowerThermal
	if pt == nil || pt.Status != device.TelemetryStatusComplete || pt.VerifiedTasksCompleted != 2 || pt.JoulesPerVerifiedTask == nil || *pt.JoulesPerVerifiedTask <= 0 {
		t.Fatalf("unexpected verified-task telemetry receipt: %+v", pt)
	}
}
