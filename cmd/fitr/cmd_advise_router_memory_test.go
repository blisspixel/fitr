package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdviseRuntimeMemoryReadsOnlyRouterListing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.RequestURI() != "/models" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"owner/demo:Q4","status":{"value":"loaded"},"memory":{"effective":{"n_ctx":8192,"devices":[{"kind":"host","name":"Host","model":11,"context":0,"compute":7}]}}}]}`)
	}))
	t.Cleanup(server.Close)
	t.Setenv("LLAMA_SERVER_URL", server.URL)
	args := []string{"--runtime-memory", "owner/demo:Q4", "--ctx", "8192", "--display", "json"}
	output, code := captureTopStdout(t, func() int { return cmdAdvise(context.Background(), args) })
	if code != exitOK || !strings.Contains(output, `"allocation_context_tokens": 8192`) || !strings.Contains(output, `"context_bytes": 0`) {
		t.Fatalf("code=%d, output=%s", code, output)
	}
}

func TestAdviseLabelsServedModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s", r.Method)
		}
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, `{"status":"ok"}`)
		case "/props":
			fmt.Fprint(w, `{"model_path":"/missing/served.gguf","build_info":"fixture"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("LLAMA_SERVER_URL", server.URL)
	output, code := captureTopStdout(t, func() int {
		return cmdAdvise(t.Context(), []string{"typo", "--backend", "llama-server", "--display", "json"})
	})
	var r struct{ Model string }
	if err := json.Unmarshal([]byte(output), &r); err != nil || code != exitOK || r.Model != "served.gguf" {
		t.Fatalf("exit=%d err=%v model=%q", code, err, r.Model)
	}
}
