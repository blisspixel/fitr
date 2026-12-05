package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func TestEndpointPreviewAndApprovedProbe(t *testing.T) {
	t.Setenv("FITR_OPENAI_API_KEY", "fixture-only-key")
	t.Setenv("FITR_OPENAI_MODEL_SHA256", "unrelated-measurement-pin")
	var calls atomic.Int32
	server := newEndpointFixture(t, &calls)
	defer server.Close()
	args := []string{"endpoint", "private-model", "--endpoint", server.URL, "-n", "4", "--timeout", "2", "--display", "json"}
	run := func(extra ...string) (string, int) {
		stdout, _, code := captureCommandOutput(t, func() int {
			return cmdExperiment(t.Context(), append(args, extra...))
		})
		return stdout, code
	}
	preview, code := run()
	var plan experiment.EndpointPlan
	if err := json.Unmarshal([]byte(preview), &plan); err != nil || code != exitOK || plan.Digest == "" || calls.Load() != 0 {
		t.Fatalf("preview made a request or failed: %d, %s", code, preview)
	}
	if _, code := run("--plan", "wrong-plan"); code != exitUsage || calls.Load() != 0 {
		t.Fatal("stale approval authorized traffic")
	}
	reportJSON, code := run("--plan", plan.Digest)
	var report experiment.EndpointReport
	if err := json.Unmarshal([]byte(reportJSON), &report); err != nil || code != exitUnresolved ||
		report.Disposition != "unresolved" || len(report.Observations) != 4 || calls.Load() != 4 {
		t.Fatalf("bad approved report: %d, %s", code, reportJSON)
	}
	for index, want := range []string{"matched", "mismatched", "refused", "endpoint_error"} {
		if report.Observations[index].Outcome != want {
			t.Errorf("request %d: got %q, want %q", index+1, report.Observations[index].Outcome, want)
		}
	}
	if report.Observations[3].HTTPStatus != http.StatusTemporaryRedirect {
		t.Fatal("report lost the status for the refused redirect")
	}
	for _, private := range []string{server.URL, "private-response", "private-model", "fixture-only-key", "FITR_CHECK_"} {
		if strings.Contains(reportJSON, private) {
			t.Errorf("report retained %q", private)
		}
	}
}

func TestEndpointDeadlineIsUnresolved(t *testing.T) {
	t.Setenv("FITR_OPENAI_API_KEY", "")
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	plan, err := experiment.NewEndpointPlan(server.URL, "fixture", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	stdout, _, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{"endpoint", "fixture", "--endpoint", server.URL,
			"-n", "1", "--timeout", "1", "--display", "json", "--plan", plan.Digest})
	})
	if code != exitUnresolved || !strings.Contains(stdout, `"outcome":"timeout"`) {
		t.Fatalf("deadline: exit %d, report %s", code, stdout)
	}
}

func newEndpointFixture(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer fixture-only-key" {
			t.Errorf("unexpected request method, path or credentials")
		}
		var payload struct {
			Model     string
			MaxTokens int `json:"max_tokens"`
			Messages  []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "private-model" ||
			payload.MaxTokens != 32 || len(payload.Messages) != 1 ||
			!strings.Contains(payload.Messages[0].Content, fmt.Sprintf("FITR_CHECK_%02d", number)) {
			t.Errorf("unexpected synthetic request: %+v (%v)", payload, err)
		}
		switch number {
		case 1:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"FITR_CHECK_01"},"finish_reason":"stop"}]}`)
		case 2:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"private-response"},"finish_reason":"stop"}]}`)
		case 3:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","refusal":"FITR_CHECK_03"},"finish_reason":"stop"}]}`)
		case 4:
			http.Redirect(w, r, "/out-of-plan", http.StatusTemporaryRedirect)
		default:
			t.Error("probe exceeded the request limit")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
}
