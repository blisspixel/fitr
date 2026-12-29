package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatStreamReassemblesNDJSONToolCalls(t *testing.T) {
	var gotPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"index":0,"name":"lookup","arguments":"{\"city\":"}}]},"done":false}` + "\n"))
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"index":0,"arguments":"\"Osaka\"}"}}]},"done":false}` + "\n"))
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","prompt_eval_count":30,"eval_count":11,"eval_duration":500000000,"prompt_eval_duration":100000000}` + "\n"))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	msg, m, err := c.ChatStream(context.Background(), "qwen3:8b",
		[]Message{{Role: "user", Content: "find Osaka"}},
		[]Tool{{Type: "function", Function: ToolFunction{Name: "lookup"}}},
		Deterministic(128, 8192))
	if err != nil {
		t.Fatalf("ChatStream error: %v", err)
	}
	if gotPayload["stream"] != true || gotPayload["think"] != false {
		t.Fatalf("payload = %+v", gotPayload)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "lookup" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if string(msg.ToolCalls[0].Function.Arguments) != `{"city":"Osaka"}` {
		t.Fatalf("arguments = %s", msg.ToolCalls[0].Function.Arguments)
	}
	if m.PromptTokens != 30 || m.EvalCount != 11 || m.DoneReason != "stop" {
		t.Fatalf("metrics = %+v", m)
	}
}

func TestParseChatNDJSONStreamObjectToolCallsAndMalformedNoRepair(t *testing.T) {
	t.Run("unindexed object tool calls", func(t *testing.T) {
		body := strings.Join([]string{
			`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"a","arguments":{"x":1}}}]},"done":false}`,
			`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"b","arguments":{"y":"ok"}}}]},"done":false}`,
			`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","prompt_eval_count":12,"eval_count":6}`,
		}, "\n")
		msg, m, err := ParseChatNDJSONStream(strings.NewReader(body), time.Now(), "", 64)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(msg.ToolCalls) != 2 || msg.ToolCalls[0].Function.Name != "a" || msg.ToolCalls[1].Function.Name != "b" {
			t.Fatalf("tool calls = %+v", msg.ToolCalls)
		}
		if m.PromptTokens != 12 || m.EvalCount != 6 {
			t.Fatalf("metrics = %+v", m)
		}
	})

	t.Run("malformed string arguments stay unrepaired", func(t *testing.T) {
		body := strings.Join([]string{
			`{"message":{"role":"assistant","tool_calls":[{"index":0,"function":{"name":"a","arguments":"{\"x\":"}}]},"done":false}`,
			`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"length","prompt_eval_count":10,"eval_count":64}`,
		}, "\n")
		msg, m, err := ParseChatNDJSONStream(strings.NewReader(body), time.Now(), "", 64)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !m.Truncated || len(msg.ToolCalls) != 1 {
			t.Fatalf("msg=%+v m=%+v", msg, m)
		}
		var raw string
		if err := json.Unmarshal(msg.ToolCalls[0].Function.Arguments, &raw); err != nil || raw != `{"x":` {
			t.Fatalf("args repaired: %s (err=%v)", msg.ToolCalls[0].Function.Arguments, err)
		}
	})
}

func TestParseChatNDJSONStreamRejectsInvalidFrames(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "missing terminal frame",
			body:    `{"message":{"role":"assistant","content":"hi"},"done":false}` + "\n",
			wantErr: "before a terminal frame",
		},
		{
			name: "data after terminal frame",
			body: `{"message":{"role":"assistant","content":"hi"},"done":true,"done_reason":"stop"}` + "\n" +
				`{"message":{"role":"assistant","content":"late"},"done":false}` + "\n",
			wantErr: "after the terminal frame",
		},
		{
			name: "dropped index frame gap",
			body: `{"message":{"role":"assistant","tool_calls":[{"index":1,"function":{"name":"a","arguments":{}}}]},"done":false}` + "\n" +
				`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop"}` + "\n",
			wantErr: "dropped stream frame",
		},
		{
			name:    "negative metric",
			body:    `{"message":{"role":"assistant","content":"hi"},"done":true,"done_reason":"stop","eval_count":-1}` + "\n",
			wantErr: "negative metric",
		},
		{
			name:    "non assistant role",
			body:    `{"message":{"role":"user","content":"hi"},"done":true,"done_reason":"stop"}` + "\n",
			wantErr: "want assistant",
		},
		{
			name:    "mixed indexed and unindexed",
			body:    `{"message":{"role":"assistant","tool_calls":[{"index":0,"function":{"name":"a","arguments":{}}},{"function":{"name":"b","arguments":{}}}]},"done":true,"done_reason":"stop"}` + "\n",
			wantErr: "mixes indexed and unindexed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ParseChatNDJSONStream(strings.NewReader(tc.body), time.Now(), "", 64)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}

	t.Run("remote execution rejected", func(t *testing.T) {
		body := `{"message":{"role":"assistant","content":"hi"},"remote_host":"cloud.example","done":true}` + "\n"
		_, _, err := ParseChatNDJSONStream(strings.NewReader(body), time.Now(), "", 64)
		if !errors.Is(err, ErrRemoteExecution) {
			t.Fatalf("err = %v, want ErrRemoteExecution", err)
		}
	})
}
