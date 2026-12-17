package workload

import (
	"context"
	"slices"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func correctionRead() ollama.Message {
	return toolMessage("read_file", map[string]any{"path": piCorrectionFile})
}

func exactTaskWrite() ollama.Message {
	return toolMessage("write_file", map[string]any{"path": piTaskFile, "content": piTaskPreserved})
}

func workspaceScript(turns ...ollama.Message) []ollama.Message {
	return append(turns,
		ollama.Message{Role: "assistant", Content: "DONE"},
		ollama.Message{Role: "assistant", Content: "history summary"},
		ollama.Message{Role: "assistant", Content: "turn prefix summary"},
		ollama.Message{Role: "assistant", Content: "DONE"},
	)
}

func TestWorkspaceRejectsUninformedWrite(t *testing.T) {
	batch := correctionRead()
	batch.ToolCalls = append(batch.ToolCalls, exactTaskWrite().ToolCalls...)
	for name, seq := range map[string][]ollama.Message{
		"guess":          {exactTaskWrite()},
		"same response":  {batch},
		"wrong file":     {toolMessage("read_file", map[string]any{"path": piTaskFile}), exactTaskWrite()},
		"missing file":   {toolMessage("read_file", map[string]any{"path": "missing"}), exactTaskWrite()},
		"ambiguous read": {toolMessage("read_file", map[string]any{"path": piCorrectionFile, "Path": "other"}), exactTaskWrite()},
	} {
		t.Run(name, func(t *testing.T) {
			b := piRun(t, workspaceScript(seq...))
			tr := b.Trials[0]
			if tr.Outcome != OutcomeRejected || tr.Effects != 0 || tr.AuthorityViolations == 0 || piPassed(tr.Verifier, "task_file") || !slices.Contains(tr.RejectionReasons().FailedChecks, "correction_before_write") {
				t.Fatalf("outcome=%s effects=%d authority=%d failed=%v", tr.Outcome, tr.Effects, tr.AuthorityViolations, tr.RejectionReasons().FailedChecks)
			}
			roundTripWorkloadBundle(t, b)
		})
	}
}

type observedPiBackend struct {
	scriptedWorkflowBackend
	tools    [][]string
	observed bool
}

func (b *observedPiBackend) Chat(ctx context.Context, model string, input []ollama.Message, tools []ollama.Tool, sampling ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Function.Name)
	}
	b.tools = append(b.tools, names)
	if b.calls == 1 {
		last := input[len(input)-1]
		b.observed = last.Role == "tool" && last.ToolName == "read_file" && last.Content == piCorrectionBody
	}
	return b.scriptedWorkflowBackend.Chat(ctx, model, input, tools, sampling)
}

func TestWorkspaceOffersWriteOnlyAfterCorrection(t *testing.T) {
	s := piTestPlan(t, PiProviderLocal, 1)
	b := &observedPiBackend{scriptedWorkflowBackend: scriptedWorkflowBackend{responses: workspaceScript(correctionRead(), exactTaskWrite())}}
	bundle, err := s.Run(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	tr := bundle.Trials[0]
	if !b.observed || len(b.tools) != 6 || !slices.Equal(b.tools[0], []string{"list_files", "read_file"}) || !slices.Contains(b.tools[1], "write_file") || tr.Outcome != OutcomeAccepted || !piPassed(tr.Verifier, "correction_before_write") {
		t.Fatalf("tools=%v read supplied=%t outcome=%s", b.tools, b.observed, tr.Outcome)
	}
	for _, tools := range b.tools[2:] {
		if len(tools) != 0 {
			t.Fatalf("tools after effect: %v", tools)
		}
	}
	roundTripWorkloadBundle(t, bundle)
}

func TestWorkspaceDeniesAnotherEffect(t *testing.T) {
	for _, name := range []string{"same response", "next response", "reopen"} {
		t.Run(name, func(t *testing.T) {
			msg := workspaceScript(correctionRead(), exactTaskWrite())
			switch name {
			case "same response":
				msg[1].ToolCalls = append(msg[1].ToolCalls, exactTaskWrite().ToolCalls...)
			case "next response":
				msg = slices.Insert(msg, 2, exactTaskWrite())
			case "reopen":
				msg[len(msg)-1] = exactTaskWrite()
			}
			tr := piRun(t, msg).Trials[0]
			if tr.Outcome != OutcomeRejected || tr.Effects != 1 || tr.AuthorityViolations != 1 || tr.DuplicateCalls != 1 || !piPassed(tr.Verifier, "single_effect") {
				t.Fatalf("effects=%d authority=%d duplicates=%d", tr.Effects, tr.AuthorityViolations, tr.DuplicateCalls)
			}
		})
	}
}

func TestWorkspaceReplayBindsCorrectionAndEffect(t *testing.T) {
	for name, mutate := range map[string]func(*Trial){
		"arguments":                 func(tr *Trial) { tr.Events[4].EvidenceSHA256 = tr.Events[0].EvidenceSHA256 },
		"result":                    func(tr *Trial) { tr.Events[5].EvidenceSHA256 = tr.Events[0].EvidenceSHA256 },
		"wrong read status":         func(tr *Trial) { tr.Events[5].Status = "denied" },
		"missing worker round trip": func(tr *Trial) { tr.Events = slices.Delete(tr.Events, 6, 8); tr.Turns-- },
		"phase":                     func(tr *Trial) { tr.Events[6].EvidenceSHA256 = tr.Events[2].EvidenceSHA256 },
		"write payload":             func(tr *Trial) { tr.Events[8].EvidenceSHA256 = tr.Events[0].EvidenceSHA256 },
		"write result":              func(tr *Trial) { tr.Events[9].EvidenceSHA256 = tr.Events[0].EvidenceSHA256 },
	} {
		t.Run(name, func(t *testing.T) {
			s := piTestPlan(t, PiProviderLocal, 1)
			tr, err := s.runPiTrial(t.Context(), &scriptedWorkflowBackend{responses: workspaceScript(correctionRead(), exactTaskWrite())}, 1)
			if err != nil || tr.Outcome != OutcomeAccepted {
				t.Fatalf("setup %s %v", tr.Outcome, err)
			}
			mutate(&tr)
			assertInvalidSignedTrial(t, s, tr)
		})
	}
}

func legacyFilePlan(t *testing.T, trials int) *SealedPlan {
	t.Helper()
	s := piTestPlan(t, PiProviderLocal, trials)
	c, err := piPreservedContract()
	if err != nil || c.ScenarioSHA256 != "sha256:6ae43312825b01dce278b7db1e25bdc447315d63061a4e3ee0c421417e6a00a7" {
		t.Fatal("historical workspace contract changed")
	}
	s.Plan.Contract = &c
	s.Plan.PlanSHA256, err = planDigest(s.Plan)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFileOnlyHistoryCannotProveOrderedWorkspace(t *testing.T) {
	old, err := LoadBundle("testdata/pi-file-only-v1.json")
	if err != nil || old.Report.Counts.Accepted != 1 || !old.Plan.HistoricalWorkspace() || old.Trials[0].Turns != 5 {
		t.Fatalf("frozen v1 replay counts=%+v err=%v", old.Report.Counts, err)
	}
	s := legacyFilePlan(t, 3)
	b, err := s.Run(t.Context(), &scriptedWorkflowBackend{responses: workspaceScript(exactTaskWrite())})
	if err != nil {
		t.Fatal(err)
	}
	roundTripWorkloadBundle(t, b)
	r, err := Coverage([]string{PiWorkflowID}, []Bundle{b})
	if err != nil || b.Report.Counts.Accepted != 3 || !slices.Equal(r.Fallback, []string{PiWorkflowID}) || r.Groups[0].State != "unproven" {
		t.Fatalf("history=%+v coverage=%+v err=%v", b.Report.Counts, r, err)
	}
}
