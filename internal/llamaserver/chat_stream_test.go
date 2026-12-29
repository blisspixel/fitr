package llamaserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/blisspixel/fitr/internal/oai"
	"github.com/blisspixel/fitr/internal/ollama"
)

func TestChatStreamIncludesExtensionsAndReassemblesTools(t *testing.T) {
	var gotPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_0\",\"type\":\"function\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{\\\"id\\\":\"}}]}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"42}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":18,\"completion_tokens\":7}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	msg, m, err := c.ChatStream(context.Background(), "m.gguf",
		[]ollama.Message{{Role: "user", Content: "lookup 42"}},
		[]ollama.Tool{{Type: "function", Function: ollama.ToolFunction{Name: "lookup"}}},
		ollama.Deterministic(64, 4096),
		oai.ChatRouteOptions{IncludeUsage: true})
	if err != nil {
		t.Fatalf("ChatStream error: %v", err)
	}
	if gotPayload["stream"] != true || gotPayload["top_k"] != float64(1) || gotPayload["repeat_penalty"] != float64(1) {
		t.Fatalf("payload = %+v", gotPayload)
	}
	if len(msg.ToolCalls) != 1 || string(msg.ToolCalls[0].Function.Arguments) != `{"id":42}` {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if !m.ClientDerived || m.DoneReason != "tool_calls" {
		t.Fatalf("metrics = %+v", m)
	}
}
