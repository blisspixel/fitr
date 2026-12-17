package workload

import (
	"errors"
	"strings"
)

// A completion key belongs to its plan. Even a valid signature cannot
// substitute for checking the fixed workflow against the declared schedule.
func validateFixedEvents(t Trial, p Plan, stats eventStats) error {
	if p.Workflow != WorkflowID && p.Workflow != PiWorkflowID {
		return nil
	}
	expected, err := hashValue("fitr.workload.event.v1", scenarioRelease(p.Workflow, t.Index))
	if err != nil || expected != t.Events[0].EvidenceSHA256 {
		return errors.New("workload release does not match its scenario and trial")
	}
	if t.Attempts != 1 || stats.approvalsGranted+stats.approvalsDenied+stats.escalations+stats.humanWaits+stats.retries != 0 {
		return errors.New("fixed workload does not support retries, approvals, escalation or human wait")
	}
	if err := validateFixedTools(t, p.Workflow); err != nil {
		return err
	}
	if p.Workflow == PiWorkflowID {
		return validatePiSchedule(t, stats)
	}
	if stats.summaryCalls+stats.compactions+stats.resumes != 0 || t.SummaryCalls != 0 || t.Effects != 0 {
		return errors.New("policy repair contains workspace session events")
	}
	return nil
}

func validateFixedTools(t Trial, workflow string) error {
	writes, violations := 0, 0
	for _, e := range t.Events {
		if e.Attempt != 1 {
			return errors.New("fixed workload event belongs to a different attempt")
		}
		if e.Type != EventToolCompleted {
			continue
		}
		switch e.Tool {
		case "write_file":
			writes++
			if e.Status == "denied" {
				violations++
			}
		case "list_files", "read_file":
		case "run_checks":
			if workflow == PiWorkflowID && e.Status == "denied" {
				violations++
			}
		default:
			hash, ok := strings.CutPrefix(e.Tool, "unknown:")
			if !ok || !validSHA256(hash) || (e.Status != "denied" && e.Status != "malformed") {
				return errors.New("invalid retained workload tool")
			}
			if e.Status == "denied" {
				violations++
			}
		}
	}
	if violations > t.AuthorityViolations {
		return errors.New("workload omits a denied action outside its authority")
	}
	if workflow == WorkflowID && t.Verifier.Accepted && writes == 0 {
		return errors.New("policy repair has no write to the initial policy")
	}
	return nil
}

// A failed request may end the session at any prefix of the schedule.
// Otherwise require ordinary turns, the summary pair, one sealed checkpoint,
// its immediate resume and the final request, in that order.
func validatePiSchedule(t Trial, stats eventStats) error {
	ordinary, summaries, reopened := 0, 0, 0
	compacted, resumed := false, false
	for _, e := range t.Events {
		switch e.Type {
		case EventModelStarted:
			switch {
			case e.Class == piSummaryClass:
				if ordinary == 0 || compacted {
					return errors.New("workspace summary outside the split")
				}
				summaries++
			case resumed:
				reopened++
			case summaries != 0:
				return errors.New("workspace request before resume")
			default:
				ordinary++
			}
		case EventToolStarted:
			if summaries > 0 && !resumed {
				return errors.New("workspace summary cannot execute tools")
			}
		case EventCompactionStarted:
			if summaries != piSummaryCalls || compacted || e.Actor != "harness" || e.Status != "compacting" {
				return errors.New("unexpected workspace compaction")
			}
			compacted = true
		case EventCompactionCompleted:
			if !matchesCheckpoint(e, t.Verifier) {
				return errors.New("workspace checkpoint evidence does not match the verifier")
			}
		case EventCheckpointResumed:
			if !compacted || e.Actor != "harness" || e.Status != "resumed" {
				return errors.New("invalid workspace resume")
			}
			resumed = true
		}
	}
	if ordinary < 1 || ordinary > piOrdinaryCap || compacted != resumed || reopened > piReopenTurns || resumed != (reopened == 1) {
		return errors.New("workspace requests do not match the sealed split schedule")
	}
	if !resumed && stats.lastModelStatus == "completed" {
		return errors.New("workspace ended before the reopen request")
	}
	return nil
}

func matchesCheckpoint(e Event, receipt VerifierReceipt) bool {
	digest, err := hashValue("fitr.workload.event.v1", map[string]string{"checkpoint_sha256": receipt.CheckpointSHA256})
	return err == nil && digest == e.EvidenceSHA256 && e.Actor == "harness" && e.Status == "compacted"
}
