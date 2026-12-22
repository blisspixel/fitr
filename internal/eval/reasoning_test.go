package eval

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestClassifyReasoningFailureModes(t *testing.T) {
	looping := strings.Repeat("The model repeats the exact same reasoning step again without concluding.\n", 8)

	unclosed := ClassifyReasoningFailure("<think>"+looping, "", true)
	if unclosed.Disposition != ReasoningUnclosedTrace || !unclosed.ThinkingLoop || unclosed.ThinkingRepetition == nil {
		t.Fatalf("unclosed got %+v", unclosed)
	}
	starved := ClassifyReasoningFailure("", "reasoning ran out before closing", true)
	if starved.Disposition != ReasoningBudgetStarvation || starved.ThinkingChars == 0 {
		t.Fatalf("starved got %+v", starved)
	}
	loopOnly := ClassifyReasoningFailure("wrong answer", looping, false)
	if loopOnly.Disposition != ReasoningThinkingLoop || !loopOnly.ThinkingLoop || loopOnly.ThinkingRepetition == nil {
		t.Fatalf("loopOnly got %+v", loopOnly)
	}
	wrongClean := ClassifyReasoningFailure("<think>short thought</think>42", "", false)
	if wrongClean.Disposition != "" || wrongClean.ThinkingLoop || wrongClean.ThinkingRepetition != nil {
		t.Fatalf("ordinary wrong answer got false disposition %+v", wrongClean)
	}
}

func TestRunCheckRecordsReasoningAccountingWithoutRawText(t *testing.T) {
	spec := CheckSpec{
		ID: "s1", Kind: "check", Need: "instruction_precision", Family: "static", NumPredict: 64,
		Params: map[string]any{"prompt": "Reply OK", "grader": map[string]any{"type": "exact", "expected": "OK"}},
	}
	tok := 48
	secretTrace := "CANARY_RAW_THINKING_TEXT " + strings.Repeat("repeating line\n", 10)
	b := &fakeBackend{
		genTexts: []string{""},
		gens: []ollama.Metrics{{
			Truncated:       true,
			ReasoningTokens: &tok,
			ThinkingChars:   len(secretTrace),
			ThinkingText:    secretTrace,
		}},
	}
	out, err := RunCheck(context.Background(), b, "m", spec, 1)
	if err != nil {
		t.Fatal(err)
	}
	if out.Pass || out.ReasoningDisposition != ReasoningBudgetStarvation || out.ParserOutcome != ReasoningBudgetStarvation {
		t.Fatalf("check outcome = %+v", out)
	}
	if out.ReasoningTokens == nil || *out.ReasoningTokens != 48 || out.ThinkingChars != len(secretTrace) {
		t.Fatalf("token accounting = %+v", out)
	}
	raw, err := json.Marshal(out)
	if err != nil || strings.Contains(string(raw), "CANARY_RAW_THINKING_TEXT") {
		t.Fatalf("raw thinking leaked into JSON: %s (err=%v)", raw, err)
	}
}

func TestRunToolChannelCheckInlineUnclosedTrace(t *testing.T) {
	spec := CheckSpec{ID: "tc1", Kind: "check", Need: "tool_calling", Family: "tool_call", NumPredict: 32}
	b := &fakeBackend{
		turns: []fakeTurn{{
			msg: ollama.Message{Role: "assistant", Content: "<think>still deciding whether to call"},
			m:   ollama.Metrics{Truncated: true},
		}},
	}
	out, err := RunCheck(context.Background(), b, "m", spec, 1)
	if err != nil {
		t.Fatal(err)
	}
	if out.Pass || out.ReasoningDisposition != ReasoningUnclosedTrace || out.ParserOutcome != ReasoningUnclosedTrace || out.ThinkingChars == 0 {
		t.Fatalf("tool check outcome = %+v", out)
	}

	restraint := CheckSpec{ID: "tr1", Kind: "check", Need: "tool_restraint", Family: "tool_irrelevance", NumPredict: 32}
	b2 := &fakeBackend{
		turns: []fakeTurn{{
			msg: ollama.Message{Role: "assistant", Content: "", Thinking: "evaluating whether tools apply"},
			m:   ollama.Metrics{Truncated: true, ThinkingText: "evaluating whether tools apply", ThinkingChars: 32},
		}},
	}
	out2, err := RunCheck(context.Background(), b2, "m", restraint, 1)
	if err != nil {
		t.Fatal(err)
	}
	if out2.Pass || out2.ReasoningDisposition != ReasoningBudgetStarvation || out2.ParserOutcome != ReasoningBudgetStarvation {
		t.Fatalf("restraint check outcome = %+v", out2)
	}
}

func FuzzClassifyReasoningFailure(f *testing.F) {
	f.Add("<think>unclosed", "", true)
	f.Add("<think>ok</think>answer", "channel trace", false)
	f.Add("", strings.Repeat("looping step\n", 20), true)
	f.Fuzz(func(t *testing.T, visible, channel string, truncated bool) {
		if len(visible) > 16384 || len(channel) > 16384 {
			return
		}
		_ = ClassifyReasoningFailure(visible, channel, truncated)
	})
}

func TestToolIrrelevanceRejectsEmptyOutsideThinking(t *testing.T) {
	spec := CheckSpec{ID: "tr-think", Kind: "check", Need: "tool_restraint", Family: "tool_irrelevance", NumPredict: 32}
	b := &fakeBackend{
		turns: []fakeTurn{
			{
				msg: ollama.Message{Role: "assistant", Content: "<think>still deciding whether to call"},
				m:   ollama.Metrics{Truncated: true},
			},
			{
				msg: ollama.Message{Role: "assistant", Content: "<think>done thinking</think>   "},
				m:   ollama.Metrics{Truncated: true},
			},
			{
				msg: ollama.Message{Role: "assistant", Content: "<think>no tool needed</think>Here is a haiku about winter."},
				m:   ollama.Metrics{},
			},
		},
	}
	out1, err := RunCheck(context.Background(), b, "m", spec, 1)
	if err != nil || out1.Pass || out1.Outcome != OutcomeFail || out1.ReasoningDisposition != ReasoningUnclosedTrace {
		t.Fatalf("unclosed inline think got %+v (err=%v)", out1, err)
	}
	out2, err := RunCheck(context.Background(), b, "m", spec, 2)
	if err != nil || out2.Pass || out2.Outcome != OutcomeFail || out2.ReasoningDisposition != ReasoningBudgetStarvation {
		t.Fatalf("empty outside closed think got %+v (err=%v)", out2, err)
	}
	out3, err := RunCheck(context.Background(), b, "m", spec, 3)
	if err != nil || !out3.Pass || out3.Outcome != OutcomePass || out3.ReasoningDisposition != "" {
		t.Fatalf("answered reply outside think got %+v (err=%v)", out3, err)
	}
}
