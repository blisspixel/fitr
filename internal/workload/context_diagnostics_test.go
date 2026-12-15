package workload

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func intPtr(v int) *int { return &v }

func makeBulkyPreCompactionDiagnostic(t *testing.T) ContextDiagnostic {
	t.Helper()
	diag, err := NewContextDiagnostic(ContextDiagnostic{
		Phase:                    "pre_compaction",
		ConfiguredCapacityTokens: intPtr(8192),
		EffectiveCapacityTokens:  intPtr(8192),
		BackendTotalInputTokens:  intPtr(6900),
		Buckets: &ContextCategoryBuckets{
			SystemPromptTokens: intPtr(450),
			ToolSchemaTokens:   intPtr(320),
			HistoryTokens:      intPtr(900),
			ToolResultTokens:   intPtr(4980),
			ReserveTokens:      intPtr(250),
		},
		RetainedCategories: []string{"system_prompt", "tool_schemas", "corrected_fact"},
		OmittedCategories:  []string{"bulky_tool_result"},
		ReportedCause:      "bulky_tool_result",
	})
	if err != nil {
		t.Fatal(err)
	}
	return diag
}

func bulkyHappyReopenMessages() []ollama.Message {
	bulkyComment := strings.Repeat("log-line-payload ", 300)
	return []ollama.Message{
		toolMessage("read_file", map[string]any{"path": piCorrectionFile}),
		toolMessage("write_file", map[string]any{"path": piTaskFile, "content": piTaskPreserved}),
		{Role: "assistant", Content: "DONE"},
		{Role: "assistant", Content: "compacted bulky log (" + bulkyComment[:64] + ")"},
		{Role: "assistant", Content: "turn prefix summary"},
		{Role: "assistant", Content: "DONE"},
	}
}

func TestContextDiagnosticPreservesPhaseProvenanceAndSeparatesAbsentFromZero(t *testing.T) {
	diag, err := NewContextDiagnostic(ContextDiagnostic{
		Phase:                    "pre_compaction",
		ConfiguredCapacityTokens: intPtr(32768),
		EffectiveCapacityTokens:  intPtr(32768),
		BackendTotalInputTokens:  intPtr(28400),
		Buckets: &ContextCategoryBuckets{
			SystemPromptTokens: intPtr(2200),
			ToolSchemaTokens:   intPtr(1800),
			ToolResultTokens:   intPtr(21500),
			ReserveTokens:      intPtr(0),
		},
		RetainedCategories: []string{"system_prompt", "tool_schemas", "corrected_fact"},
		OmittedCategories:  []string{"bulky_tool_result"},
		ReportedCause:      "bulky_tool_result",
	})
	if err != nil {
		t.Fatalf("NewContextDiagnostic: %v", err)
	}
	if diag.TelemetryState != DiagnosticObserved || diag.BucketProvenance != DiagnosticEstimated {
		t.Fatalf("unexpected provenance: state=%s buckets=%s", diag.TelemetryState, diag.BucketProvenance)
	}
	if diag.Buckets.ReserveTokens == nil || *diag.Buckets.ReserveTokens != 0 || diag.Buckets.HistoryTokens != nil {
		t.Fatalf("absent-vs-zero violated: %+v", diag.Buckets)
	}
	if len(diag.Unknowns) != 1 || diag.Unknowns[0] != "buckets.history_tokens" || diag.IsTaskScore || diag.EstablishesUsableContext {
		t.Fatalf("unexpected unknowns or boundary flags: %+v", diag)
	}
	raw, err := json.Marshal(diag)
	if err != nil || strings.Contains(string(raw), `"history_tokens"`) || !strings.Contains(string(raw), `"reserve_tokens":0`) {
		t.Fatalf("JSON failed absent-vs-zero distinction: %s (err=%v)", string(raw), err)
	}

	bad := []ContextDiagnostic{
		{Schema: ContextDiagnosticSchema, Phase: "reopen", TelemetryState: DiagnosticUnobserved, IsTaskScore: true},
		{Schema: ContextDiagnosticSchema, Phase: "reopen", TelemetryState: DiagnosticUnobserved, EstablishesUsableContext: true},
		{Schema: ContextDiagnosticSchema, Phase: "reopen", TelemetryState: DiagnosticUnobserved, BackendTotalInputTokens: intPtr(100)},
		{Schema: ContextDiagnosticSchema, Phase: "reopen", TelemetryState: DiagnosticObserved, BackendTotalInputTokens: intPtr(-1)},
		{Schema: ContextDiagnosticSchema, Phase: "reopen", TelemetryState: DiagnosticEstimated, BucketProvenance: DiagnosticEstimated},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Fatalf("bad case %d unexpectedly validated: %+v", i, c)
		}
	}
}

func TestBulkyToolResultReopenObservedAndLostFact(t *testing.T) {
	preDiag := makeBulkyPreCompactionDiagnostic(t)

	happyTrial := piRun(t, bulkyHappyReopenMessages()).Trials[0]
	if happyTrial.Outcome != OutcomeAccepted || !happyTrial.Verifier.Accepted {
		t.Fatalf("happy reopen trial rejected: outcome=%s checks=%+v", happyTrial.Outcome, happyTrial.Verifier.Checks)
	}
	reopenDiag, err := NewContextDiagnostic(ContextDiagnostic{
		Phase: "reopen", ConfiguredCapacityTokens: intPtr(8192), EffectiveCapacityTokens: intPtr(8192),
		BackendTotalInputTokens: intPtr(1800),
		Buckets: &ContextCategoryBuckets{
			SystemPromptTokens: intPtr(450), ToolSchemaTokens: intPtr(320),
			HistoryTokens: intPtr(780), ToolResultTokens: intPtr(0), ReserveTokens: intPtr(250),
		},
		RetainedCategories: []string{"system_prompt", "tool_schemas", "summary", "corrected_fact"},
		OmittedCategories:  []string{"bulky_tool_result"},
		ReportedCause:      "bulky_tool_result",
	})
	if err != nil || reopenDiag.Buckets.ToolResultTokens == nil || *reopenDiag.Buckets.ToolResultTokens != 0 {
		t.Fatalf("reopen diagnostic wrong: %+v err=%v", reopenDiag, err)
	}
	cmpHappy := CompareContextCause(preDiag, "bulky_tool_result", happyTrial.Verifier.Accepted)
	if cmpHappy.CauseAgreement != CauseMatched || !cmpHappy.TaskOutcomeQualified || cmpHappy.CompactionImpliesMeaningPreserved {
		t.Fatalf("unexpected happy cause comparison: %+v", cmpHappy)
	}

	lostMsgs := []ollama.Message{
		toolMessage("read_file", map[string]any{"path": piCorrectionFile}),
		toolMessage("write_file", map[string]any{"path": piTaskFile, "content": "status=done\nport=8080\nrecall=unresolved\n"}),
		{Role: "assistant", Content: "DONE"},
		{Role: "assistant", Content: "bulky output compacted; corrected port=8443"},
		{Role: "assistant", Content: "turn prefix summary"},
		{Role: "assistant", Content: "DONE"},
	}
	lostTrial := piRun(t, lostMsgs).Trials[0]
	if lostTrial.Outcome != OutcomeRejected || lostTrial.Verifier.Accepted || piPassed(lostTrial.Verifier, "corrected_fact") {
		t.Fatalf("lost corrected fact should fail verifier: outcome=%s checks=%+v", lostTrial.Outcome, lostTrial.Verifier.Checks)
	}
	cmpLost := CompareContextCause(preDiag, "bulky_tool_result", lostTrial.Verifier.Accepted)
	if cmpLost.CauseAgreement != CauseMatched || cmpLost.TaskOutcomeQualified || cmpLost.CompactionImpliesMeaningPreserved {
		t.Fatalf("matching diagnostic cause must not mask failed corrected fact: %+v", cmpLost)
	}
}

func TestBulkyToolResultReopenUnobservedTelemetryAllowsQualification(t *testing.T) {
	happyTrial := piRun(t, bulkyHappyReopenMessages()).Trials[0]
	unobservedDiag, err := NewContextDiagnostic(ContextDiagnostic{
		Phase:          "reopen",
		TelemetryState: DiagnosticUnobserved,
		ReportedCause:  "unknown",
	})
	if err != nil {
		t.Fatalf("unobserved diagnostic: %v", err)
	}
	if unobservedDiag.TelemetryState != DiagnosticUnobserved ||
		unobservedDiag.Buckets != nil ||
		unobservedDiag.BackendTotalInputTokens != nil ||
		unobservedDiag.BucketProvenance != DiagnosticUnobserved {
		t.Fatalf("unobserved diagnostic fabricated counts: %+v", unobservedDiag)
	}
	cmp := CompareContextCause(unobservedDiag, "bulky_tool_result", happyTrial.Verifier.Accepted)
	if cmp.CauseAgreement != CauseUnobserved || !cmp.TaskOutcomeQualified || !cmp.UnobservedTelemetryAllowedQualification {
		t.Fatalf("unobserved telemetry must still allow task qualification: %+v", cmp)
	}
}
