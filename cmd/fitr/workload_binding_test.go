package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkloadRequiresRuntimeDigestBeforeLocalHash(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, `{"status":"ok"}`)
		case "/props":
			fmt.Fprint(w, `{"model_path":"/missing/fixture.gguf","build_info":"fixture"}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("LLAMA_SERVER_URL", server.URL)
	stderr, code := captureTopStderr(t, func() int {
		return cmdExperimentWorkload(t.Context(), []string{"fixture.gguf", "--backend", "llama-server"})
	})
	if code != exitUnresolved || !strings.Contains(stderr, "runtime-bound digest") || !strings.Contains(stderr, "Ollama") || strings.Contains(stderr, "/missing/") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}
