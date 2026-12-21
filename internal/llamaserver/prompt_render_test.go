package llamaserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

func newApplyTemplateTestServer(t *testing.T, tmpl string, sawThink, sawParseSpecial *bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			_, _ = w.Write([]byte(`{"chat_template":` + mustJSON(tmpl) + `}`))
		case "/apply-template":
			handleTestApplyTemplate(t, w, r, sawThink)
		case "/tokenize":
			handleTestTokenize(t, w, r, sawParseSpecial)
		case "/completion":
			_, _ = w.Write([]byte(`{"content":"def f():\n    return 1\n","stop":true,"stop_type":"eos","truncated":false,"tokens_evaluated":3,"tokens_predicted":7,"timings":{"prompt_n":3,"prompt_ms":12.5,"predicted_n":7,"predicted_ms":45.0,"cache_n":0}}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func handleTestApplyTemplate(t *testing.T, w http.ResponseWriter, r *http.Request, sawThink *bool) {
	t.Helper()
	var req struct {
		Messages []map[string]string `json:"messages"`
		Kwargs   map[string]any      `json:"chat_template_kwargs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.Fatal(err)
	}
	if len(req.Messages) != 1 || req.Messages[0]["role"] != "user" {
		t.Fatalf("unexpected apply-template messages: %+v", req.Messages)
	}
	if v, ok := req.Kwargs["enable_thinking"].(bool); ok && !v {
		*sawThink = true
	}
	_, _ = w.Write([]byte(`{"prompt":"<|im_start|>user\nhi<|im_end|>\n<|im_start|>assistant\n"}`))
}

func handleTestTokenize(t *testing.T, w http.ResponseWriter, r *http.Request, sawParseSpecial *bool) {
	t.Helper()
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.Fatal(err)
	}
	if v, ok := req["parse_special"].(bool); ok && v {
		*sawParseSpecial = true
	}
	if v, ok := req["add_special"].(bool); !ok || v {
		t.Fatalf("add_special must be false, got %+v", req)
	}
	_, _ = w.Write([]byte(`{"tokens":[10,20,30]}`))
}

func TestTemplateDigestAndApplyTemplate(t *testing.T) {
	const tmpl = "{{- messages[0].content -}}"
	sum := sha256.Sum256([]byte(tmpl))
	wantDigest := "sha256:" + hex.EncodeToString(sum[:])

	var sawThink, sawParseSpecial bool
	srv := newApplyTemplateTestServer(t, tmpl, &sawThink, &sawParseSpecial)
	defer srv.Close()

	client, err := NewLocalProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	digest, supported, err := client.TemplateDigest(t.Context())
	if err != nil || !supported || digest != wantDigest {
		t.Fatalf("TemplateDigest = (%q, %v, %v), want %q", digest, supported, err, wantDigest)
	}
	rendered, err := client.ApplyTemplate(t.Context(), "hi", "disabled")
	if err != nil || !sawThink || !strings.Contains(rendered, "<|im_start|>") {
		t.Fatalf("ApplyTemplate = (%q, %v), sawThink=%v", rendered, err, sawThink)
	}
	ids, err := client.TokenIDsRendered(t.Context(), rendered)
	if err != nil || !sawParseSpecial || len(ids) != 3 {
		t.Fatalf("TokenIDsRendered = (%v, %v), sawParseSpecial=%v", ids, err, sawParseSpecial)
	}
	comp, err := client.CompleteTokenIDs(t.Context(), ids, ollama.Deterministic(700, 8192))
	if err != nil {
		t.Fatalf("CompleteTokenIDs: %v", err)
	}
	if comp.StopType != "eos" || comp.Truncated || !comp.CacheKnown || comp.CachedTokens != 0 || comp.PromptTokens != 3 || comp.PredictedCount != 7 {
		t.Fatalf("unexpected completion: %+v", comp)
	}
}

func TestApplyTemplateAndCompletionFailClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			_, _ = w.Write([]byte(`{"chat_template":""}`))
		case "/apply-template":
			http.NotFound(w, r)
		case "/completion":
			_, _ = w.Write([]byte(`{
				"content":"partial",
				"stop":true,
				"stop_type":"limit",
				"truncated":false,
				"tokens_evaluated":4,
				"tokens_predicted":700,
				"timings":{"prompt_n":4,"prompt_ms":10,"predicted_n":700,"predicted_ms":1000,"cache_n":2}
			}`))
		}
	}))
	defer srv.Close()

	client, err := NewLocalProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, supported, err := client.TemplateDigest(t.Context()); err != nil || supported {
		t.Fatalf("empty template should report unsupported cleanly: %v, %v", supported, err)
	}
	if _, err := client.ApplyTemplate(t.Context(), "hi", "disabled"); !errors.Is(err, ErrTemplateUnsupported) {
		t.Fatalf("404 apply-template err = %v, want ErrTemplateUnsupported", err)
	}
	if _, err := client.ApplyTemplate(t.Context(), "hi", "invalid"); err == nil {
		t.Fatal("accepted invalid thinking mode")
	}
	// Mismatched tokens_evaluated (4 != 5) when truncated is false must fail closed.
	if _, err := client.CompleteTokenIDs(t.Context(), []int{1, 2, 3, 4, 5}, ollama.Deterministic(700, 8192)); err == nil {
		t.Fatal("accepted prompt token mismatch")
	}
	// Matching length with stop_type=limit preserves Truncated=false (input not truncated) while marking StopType=limit.
	comp, err := client.CompleteTokenIDs(t.Context(), []int{1, 2, 3, 4}, ollama.Deterministic(700, 8192))
	if err != nil {
		t.Fatalf("CompleteTokenIDs: %v", err)
	}
	if comp.Truncated || comp.StopType != "limit" || !comp.CacheKnown || comp.CachedTokens != 2 {
		t.Fatalf("expected limit-stop un-truncated cached result, got %+v", comp)
	}
	if _, err := parseTokenCompletionResponse([]byte(`{"content":"x","stop":true,"truncated":false,"tokens_evaluated":1,"tokens_predicted":1,"timings":{"prompt_ms":NaN}}`), 1); err == nil {
		t.Fatal("accepted NaN timing")
	}
}

func FuzzDecodeApplyTemplateResponse(f *testing.F) {
	f.Add([]byte(`{"prompt":"hello"}`))
	f.Add([]byte(`{"prompt":""}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if strictjson.Validate(data) != nil {
			return
		}
		prompt, err := decodeApplyTemplateResponse(data)
		if err == nil && strings.TrimSpace(prompt) == "" {
			t.Fatal("accepted empty rendered prompt")
		}
	})
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
