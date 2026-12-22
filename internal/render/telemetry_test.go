package render

import (
	stdhtml "html"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/score"
)

func reasoningAndTelemetryView() *analysis.Report {
	meanW := 180.5
	peakW := 215.0
	peakC := 72.0
	deltaC := 8.5
	energyJ := 1805.0
	energyWh := 0.5014
	jPerTask := 451.25
	return &analysis.Report{
		Reasoning: &analysis.ReasoningSummary{
			ChecksWithReasoningTokens: 4,
			ChecksWithThinkingChars:   5,
			BudgetStarvationCount:     1,
			UnclosedTraceCount:        2,
			ThinkingLoopCount:         1,
		},
		PowerThermal: &analysis.PowerThermalSummary{
			Schema:                  device.PowerThermalReceiptSchema,
			Scope:                   device.PowerScopeAdapter,
			Source:                  "nvidia-smi",
			Status:                  device.TelemetryStatusComplete,
			DurationSeconds:         10.0,
			SampleCount:             20,
			MeanPowerWatts:          &meanW,
			PeakPowerWatts:          &peakW,
			PeakTempC:               &peakC,
			DeltaTempC:              &deltaC,
			ThermalThrottleObserved: true,
			EnergyJoules:            &energyJ,
			EnergyWh:                &energyWh,
			VerifiedTasksCompleted:  4,
			JoulesPerVerifiedTask:   &jPerTask,
		},
	}
}

func TestTelemetryAndReasoningAgreeAcrossTerminalAndHTML(t *testing.T) {
	report := reasoningAndTelemetryView()
	text := strings.Join(strings.Fields(renderContextTaskResult(t, report)), " ")
	var html strings.Builder
	if err := WriteHTML(&html, Artifact{
		Model: "m", Scorecard: score.Scorecard{Model: "m", Needs: map[string]score.Verdict{}},
		Meta: Meta{Analysis: report},
	}); err != nil {
		t.Fatal(err)
	}
	page := stdhtml.UnescapeString(html.String())
	for _, want := range []string{
		"4 check(s) reported reasoning token counts",
		"starvation=1 unclosed=2 loop=1",
		"complete (adapter nvidia-smi, 10.0s, 20 sample(s))",
		"mean 180.5 W, peak 215.0 W",
		"peak 72.0 C, delta +8.5 C",
		"1805.0 J, 0.5014 Wh, 451.2 J/verified-task (4 verified)",
		"adapter power counters measure that GPU/device adapter only",
	} {
		if !strings.Contains(text, want) || !strings.Contains(page, want) {
			t.Fatalf("surfaces disagree on %q\nterminal:\n%s\nhtml:\n%s", want, text, page)
		}
	}
}

func TestAbsentTelemetryAndReasoningEmitNothingAndUnavailableShowsReason(t *testing.T) {
	absent := renderContextTaskResult(t, &analysis.Report{})
	if strings.Contains(absent, "reasoning") || strings.Contains(absent, "power / thermal") {
		t.Fatalf("absent summaries should omit sections:\n%s", absent)
	}

	unavail := &analysis.Report{
		Reasoning: &analysis.ReasoningSummary{ChecksWithThinkingChars: 1},
		PowerThermal: &analysis.PowerThermalSummary{
			Schema:          device.PowerThermalReceiptSchema,
			Status:          device.TelemetryStatusUnavailable,
			DurationSeconds: 2.0,
			Reason:          "no telemetry samples collected",
		},
	}
	text := strings.Join(strings.Fields(renderContextTaskResult(t, unavail)), " ")
	for _, want := range []string{
		"not exposed by runtime (unmeasured)",
		"unavailable (2.0s, 0 sample(s))",
		"no telemetry samples collected",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("unavailable output missing %q:\n%s", want, text)
		}
	}
}

func TestTelemetrySanitizesStatusControlChars(t *testing.T) {
	untrusted := &analysis.Report{
		PowerThermal: &analysis.PowerThermalSummary{
			Schema:          device.PowerThermalReceiptSchema,
			Status:          "partial\x1b[31m\ninjected",
			DurationSeconds: 1.0,
		},
	}
	text := renderContextTaskResult(t, untrusted)
	if strings.ContainsRune(text, '\x1b') || strings.Contains(text, "\ninjected") {
		t.Fatalf("unsanitized control characters leaked from power status:\n%q", text)
	}
}
