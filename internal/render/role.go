package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/blisspixel/fitr/internal/role"
)

func WriteRoleLibraries(w io.Writer, libraries []role.Library, mode string) {
	p, _ := inventoryStyle(Resolve(mode) == "rich")
	width := Width()
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Head, "fitr / roles"))
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Muted, strings.Repeat("-", width-4)))
	for _, library := range libraries {
		fmt.Fprintln(w)
		Field(w, "  ", 2, library.Name, width)
		Field(w, "  evidence", 13, fmt.Sprintf("%d attached candidates | %d role revisions", len(library.Candidates), len(library.Revisions)), width)
		Field(w, "  next", 13, "fitr role review "+library.Name, width)
	}
	if len(libraries) == 0 {
		Field(w, "  ", 2, "Define what good enough means for a job.", width)
		Field(w, "  next", 13, "fitr role init coding --quality user_tasks --memory-gb 22", width)
	}
	fmt.Fprintln(w)
	Field(w, "  ", 2, "Quality and resource floors come before preference weights.", width)
}

func WriteRoleReview(w io.Writer, report role.ReviewReport, mode string) {
	p, _ := inventoryStyle(Resolve(mode) == "rich")
	width := Width()
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Head, "fitr / role review"))
	Field(w, "  ", 2, report.Role, width)
	style := p.Warn
	if report.State == "no-qualified-candidate" {
		style = p.Fail
	}
	for _, line := range wrap(roleReviewLabel(report.State), width-4) {
		fmt.Fprintf(w, "  %s\n", p.wrap(style, line))
	}
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Muted, strings.Repeat("-", width-4)))
	for index, candidate := range report.Candidates {
		writeRoleReviewCandidate(w, p, width, report, index, candidate)
	}
	if report.WeightTolerance != nil && report.WeightTolerance.Summary != "" {
		Field(w, "  tolerance", 14, report.WeightTolerance.Summary, width)
	}
	for _, gap := range report.Gaps {
		Field(w, "  gap", 14, gap, width)
	}
	fmt.Fprintln(w)
	command, why := roleReviewNext(report)
	Field(w, "  next", 14, command, width)
	if why != "" {
		Field(w, "  why", 14, why, width)
	}
	fmt.Fprintln(w)
	Field(w, "  ", 2, "Battery screening only. Preference bounds are not a joint confidence interval. No automatic adoption.", width)
}

func writeRoleReviewCandidate(w io.Writer, p palette, width int, report role.ReviewReport, index int, candidate role.Candidate) {
	fmt.Fprintln(w)
	Field(w, "  ", 2, fmt.Sprintf("%02d  %s", index+1, candidate.Model), width)
	stateStyle := p.Warn
	switch candidate.State {
	case "eligible":
		stateStyle = p.Pass
	case "ineligible":
		stateStyle = p.Fail
	}
	for _, line := range wrap(SingleLine(strings.ToUpper(candidate.State)), width-14) {
		fmt.Fprintf(w, "  state       %s\n", p.wrap(stateStyle, line))
	}
	if candidate.Preference != nil {
		Field(w, "  preference", 14, fmt.Sprintf("%.3f | bounds %.3f to %.3f", candidate.Preference.Estimate, candidate.Preference.Low, candidate.Preference.High), width)
	}
	for _, reason := range candidate.Reasons {
		Field(w, "  gap", 14, reason, width)
	}
	if candidate.Evaluation != nil {
		if reason := candidate.Evaluation.PagingReason; reason != "" {
			Field(w, "  capacity", 14, reason, width)
		}
		for _, requirement := range candidate.Evaluation.Requirements {
			Field(w, "  ", 14, requirement.ID+": "+string(requirement.State), width)
		}
	}
	if report.State == "exploration-lead" && report.Lead != "" && candidate.State == "eligible" && candidate.ID == report.Lead {
		Field(w, "  lead", 14, "Survives metric bounds and simultaneous +/-20% weight changes. Fresh confirmation still required.", width)
	}
}

func roleReviewLabel(state string) string {
	switch state {
	case "single-qualified":
		return "One candidate clears floors; fresh confirmation needed"
	case "exploration-lead":
		return "A candidate leads within the tested preferences; confirm next"
	case "no-qualified-candidate":
		return "No candidate clears every required floor"
	case "tradeoff":
		return "Evidence leaves a tradeoff; no clear preference"
	default:
		return SingleLine(state)
	}
}

func WriteRoleSelection(w io.Writer, status role.SelectionStatus, mode string) {
	p, _ := inventoryStyle(Resolve(mode) == "rich")
	width := Width()
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Head, "fitr / selected role"))
	Field(w, "  ", 2, status.Role, width)
	style := p.Warn
	if status.State == "qualified" {
		style = p.Pass
	}
	fmt.Fprintf(w, "  %s\n", p.wrap(style, strings.ToUpper(SingleLine(status.State))))
	fmt.Fprintf(w, "  %s\n", p.wrap(p.Muted, strings.Repeat("-", width-4)))
	fmt.Fprintln(w)
	writeSelectionSignature(w, p, status, width)
	if status.Selection != nil {
		Field(w, "  model", 13, status.Selection.Selected.Model.Resolved, width)
		Field(w, "  expires", 13, status.Selection.ExpiresAt, width)
	}
	if status.LastAttempt != nil {
		Field(w, "  attempt", 13, fmt.Sprintf("%s at %s | %d started", status.LastAttempt.Action, status.LastAttempt.At, status.Attempts), width)
	}
	if status.Reason != "" {
		Field(w, "  gap", 13, status.Reason, width)
	}
	if status.State != "qualified" {
		Field(w, "  next", 13, "fitr role review "+status.Role, width)
	}
	fmt.Fprintln(w)
	Field(w, "  ", 2, "Battery screening. Selection is stored in fitr; serving configuration is not changed.", width)
}
