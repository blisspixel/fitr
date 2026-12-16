package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
)

type componentBackend struct {
	*fakePrefixBackend
	missingFault bool
	lookups      int
}

func (b *componentBackend) Chat(_ context.Context, _ string, msgs []ollama.Message, tools []ollama.Tool, _ ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	if len(tools) == 0 || tools[0].Function.Name != "lookup_record" {
		return ollama.Message{}, ollama.Metrics{}, nil
	}
	b.chatCalls++
	answer := ollama.Message{Role: "assistant"}
	if last := msgs[len(msgs)-1]; last.Role == "tool" {
		b.lookups++
		if last.ToolCallID != "private-call-id" || last.ToolName != "lookup_record" {
			return answer, ollama.Metrics{}, errors.New("trace mismatch")
		}
		if strings.Contains(last.Content, "ops-7") {
			answer.Content = "ACTIVE, owner ops-7"
		} else if b.missingFault {
			return answer, ollama.Metrics{}, errors.New("private-failure")
		} else {
			answer.Content = "record not found"
		}
		return answer, ollama.Metrics{}, nil
	}
	if strings.Contains(msgs[0].Content, "8080") {
		answer.Content = "port 8080"
	} else {
		id := 407
		if strings.Contains(msgs[0].Content, "912") {
			id = 912
		}
		call := ollama.ToolCall{ID: "private-call-id"}
		call.Function.Name = "lookup_record"
		call.Function.Arguments = json.RawMessage(fmt.Sprintf(`{"record_id":%d,"include_owner":true}`, id))
		answer.ToolCalls = []ollama.ToolCall{call}
	}
	return answer, ollama.Metrics{}, nil
}

func TestPrefixRunsIndependentComponentsAtBothDepths(t *testing.T) {
	opts, _, ok := parsePrefixExperimentFlags([]string{"m", "--prefix-content", "local", "--prefix-tokens", "2000", "--ctx", "8192", "--families", "tool_call", "--components"})
	if !ok {
		t.Fatal("missing opt-in for component traces")
	}
	raw := []byte("private-corpus")
	spec, err := eval.SealPrefixPair(raw, 2000, 512, 512, 8192)
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range []bool{false, true} {
		b := &componentBackend{fakePrefixBackend: &fakePrefixBackend{effectiveObs: true, effectiveCtx: 8192}, missingFault: fault}
		rep, err := runPairedPrefixExperiment(t.Context(), b, opts, spec, raw, []string{"tool_call"})
		if err != nil || len(rep.ComponentSummary) != 2 || b.lookups != 4 || b.chatCalls != 10 {
			t.Fatalf("missing cells: %+v calls=%d %v", rep.ComponentSummary, b.chatCalls, err)
		}
		for i, cell := range rep.ComponentSummary {
			reflections := 3
			if fault {
				reflections = 2
			}
			if cell.DepthTokens != i*2000 || cell.SelectionPass != 3 || cell.SelectionTotal != 3 || cell.ExactArgsPass != 2 || cell.ExactArgsTotal != 2 || cell.LookupFaithfulnessPass != 2 || cell.LookupFaithfulnessTotal != 2 || cell.EvidenceReflectionPass != reflections || cell.EvidenceReflectionTotal != reflections {
				t.Error(cell)
			}
		}
		data, err := json.Marshal(rep)
		if err != nil || strings.Contains(string(data), "private-") {
			t.Fatal("trace content persisted")
		}
	}
}
