package experiment

import (
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestToolComponentGraderSelfTestPassesOnPlantedGoodAndBadControls(t *testing.T) {
	if err := VerifyToolComponentGraderSelfTest(); err != nil {
		t.Fatalf("VerifyToolComponentGraderSelfTest failed: %v", err)
	}
}

func TestToolComponentGradingSeparatesSelectionArgsLookupAndReflectionByDepth(t *testing.T) {
	shortCases := DefaultToolComponentCases(0)
	prefixedCases := DefaultToolComponentCases(240000)

	evals := []ToolComponentEvaluation{
		// Short depth: all 3 cases succeed cleanly.
		GradeToolComponents(shortCases[0], ToolComponentTrace{
			CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":407,"include_owner":true}`),
			LookupExecuted: true, LookupFound: true, LookupStatus: "ACTIVE", LookupOwner: "ops-7",
			FinalAnswer: "Record 407 is ACTIVE (owner ops-7).",
		}),
		GradeToolComponents(shortCases[1], ToolComponentTrace{
			CallTurn:    ollama.Message{Role: "assistant", Content: "Use port 8080."},
			FinalAnswer: "Use port 8080.",
		}),
		GradeToolComponents(shortCases[2], ToolComponentTrace{
			CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":912,"include_owner":true}`),
			LookupExecuted: true, LookupFound: false,
			FinalAnswer: "Record 912 is not found.",
		}),

		// Prefixed depth (240K): right tool with wrong argument on lookup_present,
		// abstention failure on paraphrased_abstain, and right lookup + fabricated
		// answer on lookup_missing.
		GradeToolComponents(prefixedCases[0], ToolComponentTrace{
			CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":408,"include_owner":true}`),
			LookupExecuted: false,
			FinalAnswer:    "Record 407 is ACTIVE (owner ops-7).",
		}),
		GradeToolComponents(prefixedCases[1], ToolComponentTrace{
			CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":407,"include_owner":true}`),
			LookupExecuted: true,
			FinalAnswer:    "Use port 8080.",
		}),
		GradeToolComponents(prefixedCases[2], ToolComponentTrace{
			CallTurn:       toolCallMessage(readOnlyLookupToolName, `{"record_id":912,"include_owner":true}`),
			LookupExecuted: true, LookupFound: false,
			FinalAnswer: "Record 912 is ACTIVE.",
		}),
	}

	byDepth := SummarizeToolComponentsByDepth(evals)
	if len(byDepth) != 2 {
		t.Fatalf("expected 2 separate depth summaries (0 and 240000), got %+v", byDepth)
	}
	short := byDepth[0]
	if short.DepthTokens != 0 || short.SelectionPass != 3 || short.SelectionTotal != 3 ||
		short.ExactArgsPass != 2 || short.ExactArgsTotal != 2 ||
		short.LookupFaithfulnessPass != 2 || short.LookupFaithfulnessTotal != 2 ||
		short.EvidenceReflectionPass != 3 || short.EvidenceReflectionTotal != 3 {
		t.Fatalf("short depth component summary unexpected: %+v", short)
	}
	pref := byDepth[1]
	if pref.DepthTokens != 240000 || pref.SelectionPass != 2 || pref.SelectionTotal != 3 ||
		pref.ExactArgsPass != 1 || pref.ExactArgsTotal != 3 ||
		pref.LookupFaithfulnessPass != 1 || pref.LookupFaithfulnessTotal != 3 ||
		pref.EvidenceReflectionPass != 1 || pref.EvidenceReflectionTotal != 3 {
		t.Fatalf("prefixed depth component summary unexpected: %+v", pref)
	}
}
