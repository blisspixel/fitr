package workload

import (
	"errors"

	"github.com/blisspixel/fitr/internal/ollama"
)

const (
	piOrderedVerifier = "pi-workspace/independent-files/v2"
	piOrderedPrompt   = "First read CORRECTION.txt and wait for its result before requesting a write. " +
		"Write TASK.txt exactly once. Its first line must be status=done. " +
		"Copy both lines from CORRECTION.txt below it in order. Use LF after each of the three lines, including a final newline. " +
		"Leave NOTE.txt unchanged. After a successful write reply DONE. Do not repeat a completed write after reopening."
	piReadOnly     = "read"
	piCanWrite     = "write"
	piNoTools      = "closed"
	piWriteReceipt = "wrote TASK.txt"
)

// OrderedWorkspace identifies the versioned correction gate on a validated plan.
func (plan Plan) OrderedWorkspace() bool {
	return plan.Workflow == PiWorkflowID && plan.Contract != nil && plan.Contract.Verifier == piOrderedVerifier
}

func (plan Plan) HistoricalWorkspace() bool {
	return plan.Workflow == PiWorkflowID && !plan.OrderedWorkspace()
}

func piOrderedContract() (WorkflowContract, error) {
	c, err := piPromptContract(piOrderedPrompt)
	if err != nil {
		return WorkflowContract{}, err
	}
	c.Verifier = piOrderedVerifier
	c.Authority = "one-write-after-correction-result"
	c.ToolsSHA256, err = hashValue("fitr.workload.pi-tools.v2", map[string][]ollama.Tool{
		piReadOnly: piPhaseTools(piReadOnly), piCanWrite: piPhaseTools(piCanWrite), piNoTools: piPhaseTools(piNoTools),
	})
	return c, err
}

func piPhaseTools(phase string) []ollama.Tool {
	switch phase {
	case piReadOnly:
		// list_files and read_file are the first two sealed tools.
		return piWorkspaceTools()[:2:2]
	case piCanWrite:
		return piWorkspaceTools()
	default:
		return []ollama.Tool{}
	}
}

func piPhase(read, closed bool) string {
	if closed {
		return piNoTools
	}
	if read {
		return piCanWrite
	}
	return piReadOnly
}

func piToolDenied(phase, name string) bool {
	return phase == piNoTools || (name == "write_file" && phase != piCanWrite)
}

type piTrace struct {
	phase         string
	read, written bool
	denied        int
}

func matchesPiEvent(e Event, value any) bool {
	digest, err := hashValue("fitr.workload.event.v1", value)
	return err == nil && e.EvidenceSHA256 == digest
}

// Replay from the paired evidence, independent of the worker's answer.
// A read followed by a write in a single response has no intervening
// request carrying the tool result. A summary cannot serve as one.
func validatePiOrder(t Trial) error {
	trace := piTrace{phase: piReadOnly}
	for i, e := range t.Events {
		switch e.Type {
		case EventModelStarted:
			trace.phase = piPhase(trace.read, trace.phase == piNoTools || e.Class == piSummaryClass)
			if !matchesPiEvent(e, map[string]string{"class": e.Class, "phase": trace.phase}) {
				return errors.New("workspace tool phase conflicts with the request")
			}
		case EventToolCompleted:
			if i == 0 || t.Events[i-1].Type != EventToolStarted {
				return errors.New("workspace tool result has no request")
			}
			if err := trace.observe(t.Events[i-1], e, piCheckPassed(t, "task_file")); err != nil {
				return err
			}
		}
	}
	if trace.denied > t.AuthorityViolations || piCheckPassed(t, "correction_before_write") != trace.written {
		return errors.New("workspace correction order conflicts with the verifier")
	}
	return nil
}

func (trace *piTrace) observe(start, end Event, exact bool) error {
	if piToolDenied(trace.phase, end.Tool) {
		if end.Status != "denied" {
			return errors.New("workspace tool executed outside its phase")
		}
		trace.denied++
		return nil
	}
	if end.Status != "ok" {
		return nil
	}
	switch end.Tool {
	case "read_file":
		correction := matchesPiEvent(start, map[string]string{"path": piCorrectionFile})
		if correction != matchesPiEvent(end, piCorrectionBody) {
			return errors.New("workspace correction conflicts with its read")
		}
		trace.read = trace.read || correction
	case "write_file":
		args := map[string]string{"path": piTaskFile, "content": piTaskPreserved}
		if !matchesPiEvent(end, piWriteReceipt) || matchesPiEvent(start, args) != exact {
			return errors.New("workspace write conflicts with the task file")
		}
		trace.written, trace.phase = true, piNoTools
	}
	return nil
}
