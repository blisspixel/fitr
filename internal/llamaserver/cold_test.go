package llamaserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/strictjson"
)

func TestLocalTimingProbeRefusesNonLocalAndRedirects(t *testing.T) {
	for _, url := range []string{"https://127.0.0.1:80", "http://example.org:123", "http://user@127.0.0.1:80", "http://0.0.0.0:80", "http://localhost:80", "http://127.0.0.1:0", "http://[::1]:22/path", "http://127.0.0.1:23?q=x"} {
		if _, err := NewLocalProbe(url); err == nil {
			t.Fatalf("accepted %s", url)
		}
	}
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("redirect followed") }))
	defer target.Close()
	server := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer server.Close()
	c, err := NewLocalProbe(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.TokenIDs(t.Context(), "private"); err == nil {
		t.Fatal("redirect accepted")
	}
	if c.AllIdle(t.Context()) {
		t.Fatal("redirect became idle")
	}
	if _, err := c.ProbeInfo(t.Context()); err == nil {
		t.Fatal("redirect became server")
	}
	if _, err := c.ColdTiming(t.Context(), []int{1, 2}, 16); err == nil {
		t.Fatal("redirect became timing")
	}
}

func TestTimingRejectsMalformedCounters(t *testing.T) {
	const valid = `{"cache_n":0,"prompt_n":2,"prompt_ms":10,"predicted_n":16,"predicted_ms":20}`
	for _, tail := range []string{`"draft_n":0`, `"draft_n":1,"draft_n_accepted":2`, `"draft_n":null,"draft_n_accepted":0`, `"draft_n_accepted":1`, `"draft_n":2,"draft_n_accepted":"0"`} {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(strings.TrimSuffix(valid, "}")+","+tail+"}"), &raw); err != nil {
			t.Fatal(err)
		}
		if _, err := parseColdTiming(raw, 2, 16); err == nil {
			t.Fatal(tail)
		}
	}
}

func FuzzColdTiming(f *testing.F) {
	f.Add(`{"cache_n":0,"prompt_n":2,"prompt_ms":1.5,"predicted_n":16,"predicted_ms":16}`)
	f.Add(`{"draft_n":1,"draft_n_accepted":2,"prompt_n":1}`)
	f.Fuzz(func(t *testing.T, s string) {
		var fields map[string]json.RawMessage
		if strictjson.Unmarshal([]byte(s), &fields) != nil {
			return
		}
		m, err := parseColdTiming(fields, 2, 16)
		if err == nil && m.CacheN != nil && *m.CacheN == 0 {
			if m.PromptN != 2 || m.PromptMS <= 0 || m.PredictedN != 16 || m.PredictedMS <= 0 {
				t.Fatal(m)
			}
		}
	})
}
