package workload

import (
	"errors"
	"math"
	"slices"
)

type TrialWindow struct {
	First         int           `json:"first_trial"`
	Last          int           `json:"last_trial"`
	Counts        OutcomeCounts `json:"counts"`
	ElapsedMillis int64         `json:"elapsed_ms"`
}

func CheckWindowSize(trials, size int) error {
	if size == 0 {
		return nil
	}
	if size < 1 || size > trials/2 || trials%size != 0 {
		return errors.New("use at least two equal windows without dropping any trials")
	}
	return nil
}

func (p Plan) validateWindows() error {
	if p.Schema != PlanSchema || p.Provider == PiProviderFake || p.Contract == nil || !p.Contract.Proof.CanEstablishCompletion() ||
		(p.Workflow != WorkflowID && p.Workflow != PiWorkflowID) {
		return errors.New("windows require a local verified workflow")
	}
	return CheckWindowSize(p.Trials, p.WindowTrials)
}

// SealWindows is only available before the first call to Run consumes the key.
func (s *SealedPlan) SealWindows(size int) error {
	if s == nil || len(s.privateKey) == 0 || size <= 0 || s.Plan.WindowTrials != 0 {
		return errors.New("need an unused plan and a positive window size")
	}
	if err := s.Plan.Validate(); err != nil {
		return err
	}
	p := s.Plan
	p.WindowTrials = size
	if err := p.validateWindows(); err != nil {
		return err
	}
	digest, err := planDigest(p)
	if err != nil {
		return err
	}
	p.PlanSHA256 = digest
	s.Plan = p
	return nil
}

// Use the signed index, never the incidental order of array elements.
func trialWindows(p Plan, trials []Trial) []TrialWindow {
	if p.WindowTrials <= 0 || len(trials) != p.Trials || p.validateWindows() != nil {
		return nil
	}
	windows := make([]TrialWindow, p.Trials/p.WindowTrials)
	seen := make([]bool, p.Trials)
	for _, t := range trials {
		if t.Index < 1 || t.Index > p.Trials || seen[t.Index-1] {
			return nil
		}
		seen[t.Index-1] = true
		i := (t.Index - 1) / p.WindowTrials
		w := &windows[i]
		w.First = i*p.WindowTrials + 1
		w.Last = w.First + p.WindowTrials - 1
		if t.ElapsedMillis < 0 || t.ElapsedMillis > math.MaxInt64-w.ElapsedMillis {
			return nil
		}
		w.ElapsedMillis += t.ElapsedMillis
		w.Counts.Planned++
		switch t.Outcome {
		case OutcomeAccepted:
			w.Counts.Accepted++
		case OutcomeRejected:
			w.Counts.Rejected++
		case OutcomeTimedOut:
			w.Counts.TimedOut++
		case OutcomeInfrastructure:
			w.Counts.InfrastructureFault++
		default:
			return nil
		}
	}
	return windows
}

type CoverageRow struct {
	Workflow   string         `json:"workflow"`
	State      string         `json:"state"`
	Reason     string         `json:"reason"`
	PlanSHA256 string         `json:"plan_sha256,omitempty"`
	Counts     *OutcomeCounts `json:"counts,omitempty"`
	RejectionReasons
	NextAction string `json:"next_action,omitempty"`
}

type CoverageReport struct {
	Schema           string        `json:"schema"`
	Configuration    string        `json:"configuration_sha256"`
	RequestedContext int           `json:"requested_context"`
	Groups           []CoverageRow `json:"groups"`
	Fallback         []string      `json:"fallback_required"`
}

// Coverage checks each declared task independently. A missing group stays
// missing. Never pool acceptance rates or infer the effective context here.
func Coverage(groups []string, bundles []Bundle) (CoverageReport, error) {
	report := CoverageReport{Schema: "fitr.workload.coverage.v1", Fallback: []string{}}
	if len(groups) == 0 || len(bundles) == 0 || len(bundles) > len(groups) {
		return CoverageReport{}, errors.New("declare groups and supply one or more signed bundles")
	}
	for i, g := range groups {
		if (g != WorkflowID && g != PiWorkflowID) || slices.Contains(groups[:i], g) {
			return CoverageReport{}, errors.New("unknown or duplicate workload group")
		}
	}
	rows := map[string]CoverageRow{}
	for _, b := range bundles {
		if err := b.Validate(); err != nil {
			return CoverageReport{}, err
		}
		p := b.Plan
		if !slices.Contains(groups, p.Workflow) || rows[p.Workflow].Workflow != "" {
			return CoverageReport{}, errors.New("duplicate or undeclared workload evidence")
		}
		key, err := hashValue("fitr.workload.coverage.subject.v1", []any{p.Model, p.DeviceKey, p.RequestedContext})
		if err != nil {
			return CoverageReport{}, err
		}
		if report.Configuration != "" && report.Configuration != key {
			return CoverageReport{}, errors.New("workloads have different model, device or requested context")
		}
		report.Configuration, report.RequestedContext = key, p.RequestedContext
		rows[p.Workflow] = coverageRow(b)
	}
	for _, g := range groups {
		row, ok := rows[g]
		if !ok {
			row = CoverageRow{Workflow: g, State: "unproven", Reason: "no signed bundle supplied",
				NextAction: "supply a signed " + g + " bundle from the same configuration"}
		}
		report.Groups = append(report.Groups, row)
		if row.State != "proven" {
			report.Fallback = append(report.Fallback, g)
		}
	}
	return report, nil
}

func (p Plan) HistoricalPolicy() bool {
	return p.Workflow == WorkflowID && (p.Contract == nil || p.Contract.Verifier != policyVerifierID)
}

// RejectionReasons contains only validated check codes and terminal states.
// Never copy free-form check details or report incomplete work as failed checks.
type RejectionReasons struct {
	FailedChecks []string `json:"failed_checks,omitempty"`
	WorkerStops  []string `json:"worker_stops,omitempty"`
}

func (t Trial) RejectionReasons() RejectionReasons {
	var r RejectionReasons
	r.addTrial(t)
	return r
}

func (r *RejectionReasons) addTrial(t Trial) {
	if t.Outcome != OutcomeRejected {
		return
	}
	for _, c := range t.Verifier.Checks {
		if !c.Passed && !slices.Contains(r.FailedChecks, c.Code) {
			r.FailedChecks = append(r.FailedChecks, c.Code)
		}
	}
	for _, e := range t.Events {
		if e.Type == EventWorkerCompleted && e.Status != "clean_stop" && !slices.Contains(r.WorkerStops, e.Status) {
			r.WorkerStops = append(r.WorkerStops, e.Status)
		}
	}
	slices.Sort(r.FailedChecks)
	slices.Sort(r.WorkerStops)
}

func coverageRow(b Bundle) CoverageRow {
	p, c := b.Plan, b.Report.Counts
	row := CoverageRow{Workflow: p.Workflow, PlanSHA256: p.PlanSHA256, Counts: &c}
	for _, trial := range b.Trials {
		row.addTrial(trial)
	}
	row.NextAction = "run a fresh local " + p.Workflow + " schedule with at least three trials"
	switch {
	case p.Contract == nil || !p.Contract.Proof.CanEstablishCompletion() || p.Provider == PiProviderFake || (p.Workflow == PiWorkflowID && p.Preservation == nil):
		row.State, row.Reason = "unproven", "current local verifier contract is missing"
	case p.HistoricalPolicy():
		row.State, row.Reason = "unproven", "historical policy verifier did not require exact field names"
	case p.HistoricalWorkspace():
		row.State, row.Reason = "unproven", "historical verifier did not require a correction result before writing"
	case c.InfrastructureFault > 0:
		row.State, row.Reason = "blocked", "infrastructure fault in the declared schedule"
		row.NextAction = "check the local backend and rerun the complete schedule"
	case c.Rejected > 0:
		row.State, row.Reason = "unproven", "one or more trials rejected"
		row.NextAction = "review the rejected trials and keep a fallback for " + p.Workflow
		if slices.Contains(row.FailedChecks, "correction_before_write") {
			row.NextAction = "read CORRECTION.txt, wait for its result, then write TASK.txt once in a separate turn"
		}
	case c.TimedOut > 0:
		row.State, row.Reason = "inconclusive", "trial deadline exceeded"
		row.NextAction = "check the time budget before starting a fresh schedule"
	case b.Report.Coverage == "established":
		row.State, row.Reason = "proven", "every planned trial accepted, at least three, within this workflow only"
		row.NextAction = ""
	default:
		row.State, row.Reason = "inconclusive", "fewer than three accepted trials"
	}
	return row
}
