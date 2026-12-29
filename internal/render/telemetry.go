package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/ollama"
)

type htmlTelemetrySection struct {
	Rows []htmlKV
	Note string
}

const reasoningFooterNote = "reasoning failure modes stay separate from ordinary wrong answers; absent runtime counts remain unmeasured"

func (d *textDisplay) resultReasoning(w io.Writer, report *analysis.Report, width int) {
	if report == nil || report.Reasoning == nil {
		return
	}
	fmt.Fprintf(w, "\n%s\n", d.pal.wrap(d.pal.Head, "reasoning"))
	for _, row := range reasoningRows(report.Reasoning) {
		fmt.Fprintf(w, "  %-9s %s\n", row.K, row.V)
	}
	d.footer(w, reasoningFooterNote, width, 2, 4, d.pal.Muted)
}

func (d *textDisplay) resultPowerThermal(w io.Writer, report *analysis.Report, width int) {
	if report == nil || report.PowerThermal == nil {
		return
	}
	pt := report.PowerThermal
	fmt.Fprintf(w, "\n%s\n", d.pal.wrap(d.pal.Head, "power / thermal"))
	for _, row := range powerThermalRows(pt) {
		fmt.Fprintf(w, "  %-9s %s\n", row.K, row.V)
	}
	d.footer(w, powerThermalScopeNote(pt.Scope), width, 2, 4, d.pal.Muted)
}

func setHTMLTelemetry(d *htmlData, report *analysis.Report) {
	if report == nil {
		return
	}
	d.Reasoning = htmlReasoningFrom(report.Reasoning)
	d.PowerThermal = htmlPowerThermalFrom(report.PowerThermal)
}

func htmlReasoningFrom(r *analysis.ReasoningSummary) *htmlTelemetrySection {
	if r == nil {
		return nil
	}
	return &htmlTelemetrySection{
		Rows: reasoningRows(r),
		Note: reasoningFooterNote,
	}
}

func reasoningRows(r *analysis.ReasoningSummary) []htmlKV {
	tokenLine := "not exposed by runtime (unmeasured)"
	if r.ChecksWithReasoningTokens > 0 {
		tokenLine = fmt.Sprintf("%d check(s) reported reasoning token counts", r.ChecksWithReasoningTokens)
	}
	return []htmlKV{
		{K: "mode", V: formatReasoningModeLine(r)},
		{K: "tokens", V: tokenLine},
		{K: "thinking", V: fmt.Sprintf("%d check(s) with thinking trace characters", r.ChecksWithThinkingChars)},
		{K: "failures", V: fmt.Sprintf("starvation=%d unclosed=%d loop=%d", r.BudgetStarvationCount, r.UnclosedTraceCount, r.ThinkingLoopCount)},
	}
}

func formatReasoningModeLine(r *analysis.ReasoningSummary) string {
	if r.ModeStatus == "" && r.RequestedMode == "" {
		return "not recorded"
	}
	req := formatThinkingValueLabel(r.RequestedMode)
	switch r.ModeStatus {
	case ollama.ThinkingStatusResolved:
		line := fmt.Sprintf("requested %s, resolved %s", req, SingleLine(r.ResolvedMode))
		if r.CannotDisable {
			line += " (model cannot disable thinking)"
		}
		return line
	case ollama.ThinkingStatusNotAdvertised:
		return fmt.Sprintf("requested %s, resolved not advertised", req)
	default:
		if r.ModeStatus != "" {
			return fmt.Sprintf("requested %s (%s)", req, SingleLine(r.ModeStatus))
		}
		return "requested " + req
	}
}

func formatThinkingValueLabel(value string) string {
	clean := SingleLine(value)
	if clean == "false" {
		return "false (off)"
	}
	return clean
}

func htmlPowerThermalFrom(pt *analysis.PowerThermalSummary) *htmlTelemetrySection {
	if pt == nil {
		return nil
	}
	return &htmlTelemetrySection{
		Rows: powerThermalRows(pt),
		Note: powerThermalScopeNote(pt.Scope),
	}
}

func powerThermalRows(pt *analysis.PowerThermalSummary) []htmlKV {
	meta := SingleLine(pt.Status)
	if src := powerThermalSourceLabel(pt); src != "" {
		meta += fmt.Sprintf(" (%s, %.1fs, %d sample(s))", src, pt.DurationSeconds, pt.SampleCount)
	} else {
		meta += fmt.Sprintf(" (%.1fs, %d sample(s))", pt.DurationSeconds, pt.SampleCount)
	}
	rows := []htmlKV{{K: "telemetry", V: meta}}
	if s := formatPowerLine(pt); s != "" {
		rows = append(rows, htmlKV{K: "power", V: s})
	}
	if s := formatThermalLine(pt); s != "" {
		rows = append(rows, htmlKV{K: "thermal", V: s})
	}
	if s := formatThrottleLine(pt); s != "" {
		rows = append(rows, htmlKV{K: "throttle", V: s})
	}
	if s := formatEnergyLine(pt); s != "" {
		rows = append(rows, htmlKV{K: "energy", V: s})
	}
	if pt.Reason != "" {
		rows = append(rows, htmlKV{K: "reason", V: SingleLine(pt.Reason)})
	}
	return rows
}

func powerThermalSourceLabel(pt *analysis.PowerThermalSummary) string {
	var parts []string
	if pt.Scope != "" {
		parts = append(parts, SingleLine(pt.Scope))
	}
	if pt.Source != "" {
		parts = append(parts, SingleLine(pt.Source))
	}
	return strings.Join(parts, " ")
}

func formatPowerLine(pt *analysis.PowerThermalSummary) string {
	var parts []string
	if pt.MeanPowerWatts != nil {
		parts = append(parts, fmt.Sprintf("mean %.1f W", *pt.MeanPowerWatts))
	}
	if pt.PeakPowerWatts != nil {
		parts = append(parts, fmt.Sprintf("peak %.1f W", *pt.PeakPowerWatts))
	}
	return strings.Join(parts, ", ")
}

func formatThermalLine(pt *analysis.PowerThermalSummary) string {
	var parts []string
	if pt.PeakTempC != nil {
		parts = append(parts, fmt.Sprintf("peak %.1f C", *pt.PeakTempC))
	}
	if pt.DeltaTempC != nil {
		parts = append(parts, fmt.Sprintf("delta %+.1f C", *pt.DeltaTempC))
	}
	return strings.Join(parts, ", ")
}

func formatThrottleLine(pt *analysis.PowerThermalSummary) string {
	var flags []string
	if pt.ThermalThrottleObserved {
		flags = append(flags, "thermal")
	}
	if pt.PowerThrottleObserved {
		flags = append(flags, "power")
	}
	return strings.Join(flags, ", ")
}

func formatEnergyLine(pt *analysis.PowerThermalSummary) string {
	if pt.EnergyJoules == nil && pt.EnergyWh == nil && pt.JoulesPerVerifiedTask == nil {
		return ""
	}
	var parts []string
	if pt.EnergyJoules != nil {
		parts = append(parts, fmt.Sprintf("%.1f J", *pt.EnergyJoules))
	}
	if pt.EnergyWh != nil {
		parts = append(parts, fmt.Sprintf("%.4f Wh", *pt.EnergyWh))
	}
	if pt.JoulesPerVerifiedTask != nil {
		parts = append(parts, fmt.Sprintf("%.1f J/verified-task (%d verified)", *pt.JoulesPerVerifiedTask, pt.VerifiedTasksCompleted))
	}
	return strings.Join(parts, ", ")
}

func powerThermalScopeNote(scope string) string {
	if scope == device.PowerScopeAdapter {
		return "adapter power counters measure that GPU/device adapter only; whole-system wall energy requires a system meter"
	}
	return "read-only power and thermal telemetry covers the measurement window only and does not rank devices"
}
