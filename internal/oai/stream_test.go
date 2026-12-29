package oai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestStreamedChatPayloadPreservesStrictAndOptionalFields(t *testing.T) {
	parallel := true
	msgs := []ollama.Message{{Role: "user", Content: "ping"}}
	tools := []ollama.Tool{{Type: "function", Function: ollama.ToolFunction{Name: "lookup"}}}
	s := ollama.Deterministic(128, 8192)

	strictStream := StreamedChatPayload("m", msgs, tools, s, ChatRouteOptions{
		Stream:          true,
		IncludeUsage:    true,
		ReasoningEffort: "none",
	})
	if strictStream["stream"] != true {
		t.Fatalf("stream = %v, want true", strictStream["stream"])
	}
	if strictStream["reasoning_effort"] != "none" {
		t.Fatalf("reasoning_effort = %v, want none", strictStream["reasoning_effort"])
	}
	for _, omitted := range []string{"top_k", "repeat_penalty", "tool_choice", "parallel_tool_calls"} {
		if _, exists := strictStream[omitted]; exists {
			t.Errorf("strict stream payload unexpectedly included %q", omitted)
		}
	}

	extStream := StreamedChatPayload("m", msgs, tools, s, ChatRouteOptions{
		Stream:            true,
		IncludeUsage:      true,
		IncludeExtensions: true,
		ToolChoice:        "auto",
		ParallelToolCalls: &parallel,
	})
	if extStream["top_k"] != s.TopK || extStream["repeat_penalty"] != s.RepeatPenalty {
		t.Fatalf("extensions missing: %+v", extStream)
	}
	if extStream["tool_choice"] != "auto" || extStream["parallel_tool_calls"] != true {
		t.Fatalf("declared route controls missing: %+v", extStream)
	}
}

func TestParseChatSSEStreamReassemblesFragmentedToolCalls(t *testing.T) {
	stream := strings.Join([]string{
		": keepalive comment",
		`data: {"choices":[{"delta":{"role":"assistant","reasoning_content":"check "}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"sched","arguments":"{\"day\":"}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"ule_meeting","arguments":"\"Mon\","}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"ping","arguments":"{\"ok\":true}"}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"mins\":30}"}}]},"finish_reason":"tool_calls"}]}`,
		"",
		`data: {"choices":[],"usage":{"prompt_tokens":44,"completion_tokens":19,"completion_tokens_details":{"reasoning_tokens":5}}}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")

	msg, m, err := ParseChatSSEStream(strings.NewReader(stream), StreamParseOptions{RequireUsage: true})
	if err != nil {
		t.Fatalf("ParseChatSSEStream error: %v", err)
	}
	if msg.Role != "assistant" || msg.Thinking != "check " {
		t.Fatalf("msg = %+v", msg)
	}
	if len(msg.ToolCalls) != 2 {
		t.Fatalf("tool_calls len = %d, want 2", len(msg.ToolCalls))
	}
	if msg.ToolCalls[0].ID != "call_a" || msg.ToolCalls[0].Function.Name != "schedule_meeting" {
		t.Fatalf("tool_call[0] = %+v", msg.ToolCalls[0])
	}
	var args map[string]any
	if err := json.Unmarshal(msg.ToolCalls[0].Function.Arguments, &args); err != nil {
		t.Fatalf("unmarshal tool_call[0] args: %v", err)
	}
	if args["day"] != "Mon" || args["mins"] != float64(30) {
		t.Fatalf("tool_call[0] args = %+v", args)
	}
	if msg.ToolCalls[1].ID != "call_b" || msg.ToolCalls[1].Function.Name != "ping" {
		t.Fatalf("tool_call[1] = %+v", msg.ToolCalls[1])
	}
	if m.DoneReason != "tool_calls" || m.PromptTokens != 44 || m.EvalCount != 19 || !m.ClientDerived {
		t.Fatalf("metrics = %+v", m)
	}
	if m.ReasoningTokens == nil || *m.ReasoningTokens != 5 {
		t.Fatalf("reasoning_tokens = %v, want 5", m.ReasoningTokens)
	}
}

func TestParseChatSSEStreamPreservesMalformedArgumentsWithoutRepair(t *testing.T) {
	stream := strings.Join([]string{
		`data: {"choices":[{"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"trun"}}]}}]}`,
		"",
		`data: {"choices":[{"delta":{},"finish_reason":"length"}]}`,
		"",
		`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":12}}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")

	msg, m, err := ParseChatSSEStream(strings.NewReader(stream), StreamParseOptions{RequireUsage: true})
	if err != nil {
		t.Fatalf("ParseChatSSEStream error: %v", err)
	}
	if !m.Truncated || m.DoneReason != "length" {
		t.Fatalf("metrics = %+v, want truncated length", m)
	}
	if len(msg.ToolCalls) != 1 {
		t.Fatalf("tool_calls = %+v", msg.ToolCalls)
	}
	var rawStr string
	if err := json.Unmarshal(msg.ToolCalls[0].Function.Arguments, &rawStr); err != nil || rawStr != `{"q":"trun` {
		t.Fatalf("arguments repaired or altered: %s (err=%v)", msg.ToolCalls[0].Function.Arguments, err)
	}
}

func TestParseChatSSEStreamRejectsMalformedAndDroppedFrames(t *testing.T) {
	cases := []struct {
		name, body, wantErr string
	}{
		{"missing done", "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\n", "[DONE]"},
		{"data after done", "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"late\"}}]}\n\n", "after [DONE]"},
		{"missing index", "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"function\":{\"name\":\"f\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n", "missing required index"},
		{"dropped frame index gap", "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":1,\"id\":\"c2\",\"function\":{\"name\":\"f\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1}}\n\ndata: [DONE]\n\n", "dropped stream frame"},
		{"out of range index", "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":999,\"function\":{\"name\":\"f\"}}]}}]}\n\ndata: [DONE]\n\n", "out of bounds"},
		{"conflicting tool id", "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"a\"}]}}]}\n\ndata: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"b\"}]}}]}\n\ndata: [DONE]\n\n", "conflicting id"},
		{"unsupported tool type", "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"type\":\"custom\"}]}}]}\n\ndata: [DONE]\n\n", "unsupported type"},
		{"non assistant role", "data: {\"choices\":[{\"delta\":{\"role\":\"user\",\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "want assistant"},
		{"conflicting finish reason", "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n", "conflicting finish reasons"},
		{"missing usage when required", "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "without requested usage"},
		{"duplicate json key rejected", "data: {\"choices\":[{\"delta\":{\"content\":\"a\",\"content\":\"b\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "decode chat SSE chunk"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ParseChatSSEStream(strings.NewReader(tc.body), StreamParseOptions{RequireUsage: true})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
