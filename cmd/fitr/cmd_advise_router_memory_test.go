package main

import (
	"context"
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
