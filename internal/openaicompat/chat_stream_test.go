package openaicompat

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
)

func TestChatStreamReassemblesChunkedToolCalls(t *testing.T) {
	var gotPayload map[string]any
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{\\\"k\\\":\"}}]}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"v\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":21,\"completion_tokens\":9}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})
	defer done()

	msg, m, err := c.ChatStream(context.Background(), "m",
		[]ollama.Message{{Role: "user", Content: "find k"}},
		[]ollama.Tool{{Type: "function", Function: ollama.ToolFunction{Name: "lookup"}}},
		ollama.Deterministic(64, 8192),
		oai.ChatRouteOptions{IncludeUsage: true, ReasoningEffort: "none"})
	if err != nil {
		t.Fatalf("ChatStream error: %v", err)
	}
	if gotPayload["stream"] != true || gotPayload["reasoning_effort"] != "none" {
		t.Fatalf("payload = %+v", gotPayload)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "lookup" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if string(msg.ToolCalls[0].Function.Arguments) != `{"k":"v"}` {
		t.Fatalf("arguments = %s", msg.ToolCalls[0].Function.Arguments)
	}
	if m.DoneReason != "tool_calls" || !m.ClientDerived || m.PromptTokens != 21 || m.EvalCount != 9 {
		t.Fatalf("metrics = %+v", m)
	}
}

func TestChatWithRouteNonStreamedAndPayloadErrorRedaction(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["stream"] == true {
			_, _ = w.Write([]byte("data: {\"error\":{\"type\":\"server_error\",\"message\":\"backend fault\"}}\n\n"))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"plain"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":2}}`))
	})
	defer done()

	msg, m, err := c.ChatWithRoute(context.Background(), "m",
		[]ollama.Message{{Role: "user", Content: "hi"}}, nil, ollama.Deterministic(32, 4096),
		oai.ChatRouteOptions{Stream: false, ReasoningEffort: "none"})
	if err != nil {
		t.Fatalf("non-streamed ChatWithRoute error: %v", err)
	}
	if msg.Content != "plain" || m.PromptTokens != 7 || m.EvalCount != 2 {
		t.Fatalf("got msg=%+v m=%+v", msg, m)
	}

	_, _, err = c.ChatWithRoute(context.Background(), "m",
		[]ollama.Message{{Role: "user", Content: "hi"}}, nil, ollama.Deterministic(32, 4096),
		oai.ChatRouteOptions{Stream: true, IncludeUsage: true})
	if err == nil || !strings.Contains(err.Error(), "backend fault") {
		t.Fatalf("expected APIError from SSE error frame, got %v", err)
	}
}
