package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type timingFixture struct {
	active                  atomic.Bool
	tokenizeCalls           atomic.Int32
	artifact, content, plan string
	mu                      sync.Mutex
	order                   []string
	mode                    string
}

func newTimingFixture(t *testing.T) *timingFixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "PRIVATE-PATH-CONTROL-31")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f := &timingFixture{artifact: filepath.Join(dir, "demo.gguf"), content: filepath.Join(dir, "secret.txt"), plan: filepath.Join(dir, "plan.json")}
	for _, p := range []string{f.artifact, f.content} {
		if err := os.WriteFile(p, []byte("SENSITIVE-CONTENT"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *timingFixture) endpoint(t *testing.T, name string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			model := f.artifact
			if f.mode == "different" && name == "B" {
				model += ".other"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"model_path": model, "build_info": "b12774 (171527522)", "system_info": "Vulkan", "default_generation_settings": map[string]int{"n_ctx": 128}})
		case "/slots":
			fmt.Fprintf(w, "[{\"id\":0,\"is_processing\":%t}]", (f.mode == "busy" && name == "B") || f.active.Load())
		case "/tokenize":
			f.tokenizeCalls.Add(1)
			if f.mode == "mismatch" && name == "B" {
				fmt.Fprint(w, "{\"tokens\":[0,2,3,4]}")
				return
			}
			fmt.Fprint(w, "{\"tokens\":[1,2,3,4]}")
		case "/completion":
			f.completion(t, name, w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func (f *timingFixture) run(t *testing.T, ab bool, more ...string) (string, int) {
	t.Helper()
	args := []string{"depth", "demo.gguf", "--endpoint", f.endpoint(t, "A"), "--targets", "2,4", "--step-time-limit", "1s"}
	if ab {
		args = []string{"ab", "--a", f.endpoint(t, "A"), "--b", f.endpoint(t, "B"), "--depths", "2,4", "--rounds", "4"}
	}
	args = append(args, "--live", "--content", f.content, "--artifact", f.artifact, "--plan-out", f.plan, "--display", "json")
	args = append(args, more...)
	out, stderr, code := captureCommandOutput(t, func() int { return cmdExperiment(t.Context(), args) })
	raw, _ := os.ReadFile(f.plan)
	for _, secret := range []string{"SENSITIVE-CONTENT", "secret.txt", "127.0.0.1", filepath.Base(filepath.Dir(f.artifact))} {
		if strings.Contains(out+stderr+string(raw), secret) {
			t.Fatalf("private data leaked: %s", secret)
		}
	}
	if code == exitUsage {
		t.Errorf("unexpected usage: %s", stderr)
	}
	return out, code
}

func TestLiveDepthLadderAndFaults(t *testing.T) {
	for _, tc := range []struct {
		mode, want  string
		calls, code int
	}{
		{"", "\"draft_n_accepted\":0", 2, 0}, {"slow", "skipped_projected_over_limit", 1, 4},
		{"cached", "cache_invalid", 1, 4}, {"unknown", "cache_invalid", 1, 4}, {"fault", "unavailable", 1, 4}, {"truncated", "unavailable", 1, 4}, {"timeout", "unavailable", 1, 4},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newTimingFixture(t)
			f.mode = tc.mode
			out, code := f.run(t, false)
			if code != tc.code || len(f.order) != tc.calls || !strings.Contains(out, tc.want) || !json.Valid([]byte(out)) {
				t.Fatalf("exit=%d calls=%d want %q: %.280s", code, len(f.order), tc.want, out)
			}
		})
	}
}

func TestLiveABScheduleAndRefusal(t *testing.T) {
	f := newTimingFixture(t)
	out, code := f.run(t, true)
	var report struct {
		Plan struct {
			Order []string `json:"round_order"`
		}
		Observations []json.RawMessage
	}
	if code != 0 || json.Unmarshal([]byte(out), &report) != nil || len(report.Observations) != 8 || !strings.Contains(out, "a_higher") {
		t.Fatalf("exit=%d %.320s", code, out)
	}
	if len(f.order) != 16 || strings.Join(f.order, "") != strings.Repeat(strings.Join(report.Plan.Order, ""), 2) {
		t.Fatal(f.order)
	}
	for _, mode := range []string{"mismatch", "busy", "different", "cached", "fault"} {
		f = newTimingFixture(t)
		f.mode = mode
		out, code = f.run(t, true)
		if code == 0 || strings.Contains(out, "a_higher") || ((mode == "mismatch" || mode == "busy" || mode == "different") && len(f.order) != 0) {
			t.Errorf("%s exit=%d calls=%v", mode, code, f.order)
		}
	}
}

func (f *timingFixture) completion(t *testing.T, name string, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if f.mode == "overlap" {
		f.active.Store(true)
		select {
		case <-r.Context().Done():
		case <-time.After(650 * time.Millisecond):
		}
		f.active.Store(false)
	}
	var req struct {
		Prompt  []int
		Cache   *bool `json:"cache_prompt"`
		Predict int   `json:"n_predict"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Cache == nil || *req.Cache || req.Predict != 16 || len(req.Prompt) < 2 {
		t.Errorf("bad cold request %+v %v", req, err)
	}
	if _, err := os.Stat(f.plan); err != nil {
		t.Error("plan not saved before inference")
	}
	f.mu.Lock()
	f.order = append(f.order, name)
	f.mu.Unlock()
	ms := 10
	if name == "B" {
		ms = 20
	}
	cache := "0"
	switch f.mode {
	case "slow":
		ms = 800
	case "cached":
		cache = "1"
	case "unknown":
		cache = "null"
	case "truncated":
		fmt.Fprint(w, "{\"truncated\":true}")
		return
	case "fault":
		http.Error(w, "SENSITIVE-CONTENT", http.StatusInternalServerError)
		return
	case "timeout":
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
		return
	}
	fmt.Fprintf(w, "{\"content\":\"SENSITIVE-CONTENT\",\"stop\":true,\"truncated\":false,\"tokens_evaluated\":%d,\"tokens_predicted\":16,\"timings\":{\"prompt_n\":%d,\"cache_n\":%s,\"prompt_ms\":%d,\"predicted_n\":16,\"predicted_ms\":32,\"draft_n\":4,\"draft_n_accepted\":0}}", len(req.Prompt), len(req.Prompt), cache, ms)
}

func TestComparisonDiscardsMidRequestPeerActivity(t *testing.T) {
	f := newTimingFixture(t)
	f.mode = "overlap"
	out, code := f.run(t, true)
	if code != exitUnresolved || !strings.Contains(out, "contaminated") || len(f.order) > 1 {
		t.Fatalf("exit %d requests %d", code, len(f.order))
	}
}

func TestDepthRejectsUnbackedPagingClaim(t *testing.T) {
	f := newTimingFixture(t)
	raw, code := f.run(t, false)
	var r depthResult
	if code != 0 || json.Unmarshal([]byte(raw), &r) != nil || !r.ValidLiveMeasurements() {
		t.Fatalf("bad fixture %d %.200s", code, raw)
	}
	r.Steps[0].Paged = true
	if r.ValidLiveMeasurements() {
		t.Fatal("accepted a paging claim without phase counters")
	}
}
