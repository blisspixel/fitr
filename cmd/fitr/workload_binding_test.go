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

func TestWorkloadVerificationFailureIsNotAnUnboundFile(t *testing.T) {
	for _, tc := range []struct{ name, digest, reason string }{
		{"absent", "", "did not report"},
		{"mismatch", strings.Repeat("b", 64), "does not match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, key := range []string{"TMPDIR", "TEMP", "TMP", "FITR_RESULTS"} {
				t.Setenv(key, dir)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
					t.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"data":[{"id":"demo","digest":%q}]}`, tc.digest)
			}))
			t.Cleanup(server.Close)
			t.Setenv("FITR_OPENAI_MODEL_SHA256", strings.Repeat("a", 64))
			t.Setenv("FITR_OPENAI_API_KEY", "")
			t.Setenv("FITR_OPENAI_URL", server.URL)
			stderr, code := captureTopStderr(t, func() int { return cmdExperimentWorkload(t.Context(), []string{"demo", "--backend", "openai"}) })
			if code != exitError || !strings.Contains(stderr, tc.reason) || !strings.Contains(stderr, "independent SHA-256") {
				t.Fatalf("exit %d: %s", code, stderr)
			}
		})
	}
}

func TestExperimentSpecialInputStaysOffline(t *testing.T) {
	t.Setenv("FITR_BACKEND", "auto")
	t.Setenv("FITR_DISCOVER_URLS", strings.Repeat("x", 2049))
	for _, command := range []string{"serving", "workload"} {
		t.Run(command, func(t *testing.T) {
			path := t.TempDir()
			stderr, code := captureTopStderr(t, func() int { return cmdExperiment(t.Context(), []string{command, path}) })
			if code != exitError || !strings.Contains(stderr, "regular file") {
				t.Fatalf("exit %d: %s", code, stderr)
			}
		})
	}
}
