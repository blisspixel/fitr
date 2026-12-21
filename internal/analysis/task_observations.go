package analysis

import (
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
)

// TaskObservation describes individual built-in exercises. These are recorded
// outcomes, independent of whether the device and artifact support a verdict.
// Only the combined coding denominator is sealed, so do not infer a planned
// number of trials for either half from the number that happen to be present.
type TaskObservation struct {
	Task         string `json:"task"`
	Passed       int    `json:"passed"`
	Failed       int    `json:"failed"`
	Inconclusive int    `json:"inconclusive"`
	Errors       int    `json:"errors"`
	Skipped      int    `json:"skipped"`
}

func taskObservations(r *record.Record) []TaskObservation {
	var rows []TaskObservation
	add := func(task string, c eval.OutcomeCounts) {
		if c.Observed > 0 {
			rows = append(rows, TaskObservation{Task: task, Passed: c.Passed, Failed: c.Failed,
				Inconclusive: c.Inconclusive, Errors: c.Errors, Skipped: c.Skipped})
		}
	}
	for _, task := range []struct {
		name    string
		results []eval.ExecResult
	}{
		{"code_write", r.CodeWrite}, {"code_fix", r.CodeFix},
	} {
		outcomes := make([]eval.Outcome, len(task.results))
		for i, result := range task.results {
			outcomes[i] = result.Outcome
		}
		add(task.name, eval.CountOutcomes(len(outcomes), outcomes...))
	}
	add("tools", r.EvidenceCounts["tools"])
	return rows
}
