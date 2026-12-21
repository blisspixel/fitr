package render

import (
	"fmt"

	"github.com/blisspixel/fitr/internal/analysis"
)

// The denominator includes only trials with a binary result. Keep every
// other disposition alongside it, including trials skipped before execution.
func trialLines(report *analysis.Report) (lines []string, scored bool) {
	if report == nil {
		return nil, false
	}
	for _, row := range report.TaskObservations {
		var name string
		switch row.Task {
		case "code_write":
			name = "Code writing"
		case "code_fix":
			name = "Code repair"
		case "tools":
			name = "Short tool loop"
		default:
			continue
		}
		line := name + " unscored"
		if n := row.Passed + row.Failed; n > 0 {
			line = fmt.Sprintf("%s %d/%d passed", name, row.Passed, n)
			scored = true
		}
		if row.Inconclusive > 0 {
			line += fmt.Sprintf(", %d inconclusive", row.Inconclusive)
		}
		if row.Errors == 1 {
			line += ", 1 error"
		} else if row.Errors > 1 {
			line += fmt.Sprintf(", %d errors", row.Errors)
		}
		if row.Skipped > 0 {
			line += fmt.Sprintf(", %d skipped", row.Skipped)
		}
		lines = append(lines, line)
	}
	return lines, scored
}

func promptRenderingLine(report *analysis.Report) string {
	if report == nil || report.PromptRendering == nil {
		return ""
	}
	return report.PromptRendering.Summary
}
