package llamaserver

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestControlPlaneRequestsCarryDeadline(t *testing.T) {
	c := &Client{BaseURL: "http://127.0.0.1:8080", HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > controlPlaneTimeout {
			t.Errorf("control-plane deadline = %v, %v", deadline, ok)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"model_path":"m.gguf"}`)), Request: req}, nil
	})}}
	if _, err := c.Tags(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func testClient(h http.HandlerFunc) (*Client, func()) {
	srv := httptest.NewServer(h)
	c := New()
	c.BaseURL = srv.URL
	return c, srv.Close
}

func TestGenerateParsesSSEStreamAndTimings(t *testing.T) {
	var gotPayload map[string]any
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/completion" {
			t.Errorf("path = %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "text/event-stream")
		// TTFT is wall-clock and rounded to the millisecond; on a fast runner
		// an instant reply rounds to 0.000 and the assertion below goes flaky.
		// Make the first token take real time.
		time.Sleep(15 * time.Millisecond)
		// Real llama-server SSE framing: data-prefixed chunks, final carries timings.
		w.Write([]byte(`data: {"content":"Hel","stop":false}` + "\n\n"))
		w.Write([]byte(`data: {"content":"lo","stop":false}` + "\n\n"))
		w.Write([]byte(`data: {"content":"","stop":true,"stop_type":"eos","tokens_cached":112,` +
			`"timings":{"cache_n":12,"prompt_n":100,"prompt_ms":500.0,"predicted_n":50,"predicted_ms":2000.0}}` + "\n\n"))
	})
	defer done()

	text, m, err := c.Generate(context.Background(), "m", "hi", ollama.Deterministic(64, 8192))
	if err != nil {
		t.Fatal(err)
	}
	if text != "Hello" {
		t.Fatalf("text = %q", text)
	}
	if m.PrefillTPS != 200 || m.DecodeTPS != 25 {
		t.Fatalf("tps: prefill=%v decode=%v, want 200/25", m.PrefillTPS, m.DecodeTPS)
	}
	if m.PromptTokens != 100 || m.CachedTokens != 12 {
		t.Fatalf("prompt=%d cached=%d", m.PromptTokens, m.CachedTokens)
	}
	if !m.CacheKnown {
		t.Fatal("llama-server timings.cache_n is a real receipt; CacheKnown must be set")
	}
	if m.ClientDerived {
		t.Fatal("llama-server timings are the server's; ClientDerived must stay false")
	}
	if m.TTFTSeconds <= 0 {
		t.Fatal("TTFT must be wall-clock measured, not zero")
	}
	if m.Truncated {
		t.Fatal("eos stop must not read as truncation")
	}
	// The sampling knobs that decide reproducibility must actually be sent.
	for _, k := range []string{"temperature", "top_k", "seed", "repeat_penalty", "n_predict", "n_ctx"} {
		if _, ok := gotPayload[k]; !ok {
			t.Errorf("payload missing %s", k)
		}
	}
	if _, ok := gotPayload["ignore_eos"]; ok {
		t.Fatal("ordinary generation must not suppress EOS")
	}
	if n, _ := gotPayload["n_ctx"].(float64); n != 8192 {
		t.Errorf("n_ctx = %v, want 8192", gotPayload["n_ctx"])
	}
	if _, ok := gotPayload["json_schema"]; ok {
		t.Error("plain generation must not be grammar-constrained")
	}
}

func TestGenerateDoesNotTreatSlotCacheStateAsReusedPromptTokens(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`data: {"content":"x","stop":false}` + "\n\n"))
		w.Write([]byte(`data: {"stop":true,"stop_type":"eos","tokens_cached":99,` +
			`"timings":{"prompt_n":10,"prompt_ms":1,"predicted_n":1,"predicted_ms":1}}` + "\n\n"))
	})
	defer done()
	_, m, err := c.Generate(context.Background(), "m", "hi", ollama.Deterministic(1, 2048))
	if err != nil {
		t.Fatal(err)
	}
	if m.CacheKnown || m.CachedTokens != 0 {
		t.Fatalf("ambiguous top-level tokens_cached became a reuse receipt: %+v", m)
	}
}

func TestGeneratePreservesExplicitZeroReuseReceipt(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`data: {"content":"x","stop":false}` + "\n\n"))
		w.Write([]byte(`data: {"stop":true,"stop_type":"eos",` +
			`"timings":{"cache_n":0,"prompt_n":10,"prompt_ms":1,"predicted_n":1,"predicted_ms":1}}` + "\n\n"))
	})
	defer done()
	_, m, err := c.Generate(context.Background(), "m", "hi", ollama.Deterministic(1, 2048))
	if err != nil {
		t.Fatal(err)
	}
	if !m.CacheKnown || m.CachedTokens != 0 {
		t.Fatalf("explicit zero reuse receipt = %+v, want known cache miss", m)
	}
}

func TestGenerateCanSuppressEOSForFixedLengthProbe(t *testing.T) {
	var gotPayload map[string]any
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Write([]byte(`data: {"content":"x","stop":false}` + "\n\n"))
		w.Write([]byte(`data: {"content":"","stop":true,"stop_type":"limit",` +
			`"timings":{"prompt_n":1,"prompt_ms":1,"predicted_n":1,"predicted_ms":1}}` + "\n\n"))
	})
	defer done()
	s := ollama.Deterministic(1, 2048)
	s.IgnoreEOS = true
	if _, _, err := c.Generate(context.Background(), "m", "hi", s); err != nil {
		t.Fatal(err)
	}
	if got, ok := gotPayload["ignore_eos"].(bool); !ok || !got {
		t.Fatalf("ignore_eos = %#v, want true for a fixed-length probe", gotPayload["ignore_eos"])
	}
}

func TestGenerateLimitStopIsTruncation(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`data: {"content":"x","stop":true,"stop_type":"limit",` +
			`"timings":{"prompt_n":10,"prompt_ms":10,"predicted_n":64,"predicted_ms":100}}` + "\n"))
	})
	defer done()
	_, m, err := c.Generate(context.Background(), "m", "hi", ollama.Deterministic(64, 8192))
	if err != nil || !m.Truncated {
		t.Fatalf("stop_type=limit must set Truncated (err=%v, m=%+v)", err, m)
	}
}

func TestGenerateJSONFormatSendsSchema(t *testing.T) {
	var gotPayload map[string]any
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Write([]byte(`data: {"content":"{}","stop":true,"stop_type":"eos"}` + "\n"))
	})
	defer done()
	s := ollama.Deterministic(64, 8192)
	s.Format = "json"
	if _, _, err := c.Generate(context.Background(), "m", "hi", s); err != nil {
		t.Fatal(err)
	}
	if _, ok := gotPayload["json_schema"]; !ok {
		t.Fatal("Format=json must engage the grammar-constrained path - that path is what doctor probes")
	}
}

func TestChatNormalizesOpenAIToolCalls(t *testing.T) {
	var gotReq map[string]any
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&gotReq)
		// OpenAI wire format: arguments is a STRING containing JSON.
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"",` +
			`"reasoning_content":"let me check the weather",` +
			`"tool_calls":[{"id":"call_1","type":"function",` +
			`"function":{"name":"get_weather","arguments":"{\"city\":\"Oslo\"}"}}]}}]}`))
	})
	defer done()

	msg, _, err := c.Chat(context.Background(), "m",
		[]ollama.Message{{Role: "user", Content: "weather?"}},
		[]ollama.Tool{{Type: "function"}}, ollama.Deterministic(300, 8192))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Thinking != "let me check the weather" {
		t.Fatalf("reasoning_content must land in Thinking, got %q", msg.Thinking)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_1" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	// String-encoded arguments must be normalized to object bytes so the
	// harness parses them the same way it parses Ollama's.
	var args map[string]any
	if err := json.Unmarshal(msg.ToolCalls[0].Function.Arguments, &args); err != nil {
		t.Fatalf("arguments not normalized: %v", err)
	}
	if args["city"] != "Oslo" {
		t.Fatalf("args = %v", args)
	}
}

func TestChatKeepsMalformedArgumentsMalformed(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"",` +
			`"tool_calls":[{"id":"c1","type":"function",` +
			`"function":{"name":"f","arguments":"{not json"}}]}}]}`))
	})
	defer done()
	msg, _, err := c.Chat(context.Background(), "m", nil, nil, ollama.Deterministic(64, 8192))
	if err != nil {
		t.Fatal(err)
	}
	// A broken argument string must SURVIVE as a JSON string so the tool loop
	// counts it malformed - laundering it into {} would hide the model's bug.
	var asStr string
	if json.Unmarshal(msg.ToolCalls[0].Function.Arguments, &asStr) != nil {
		t.Fatalf("malformed args should round-trip as a string, got %s", msg.ToolCalls[0].Function.Arguments)
	}
	var asObj map[string]any
	if json.Unmarshal([]byte(asStr), &asObj) == nil {
		t.Fatal("the inner payload must still not parse - that is the point")
	}
}

func TestChatRejectsInvalidRoleAndUsage(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"wrong role", `{"choices":[{"message":{"role":"user","content":"spoof"}}]}`, "want assistant"},
		{"negative usage", `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":-1,"completion_tokens":1}}`, "negative token usage"},
		{"no choices", `{"choices":[]}`, "exactly one"},
		{"multiple choices", `{"choices":[{"message":{"role":"assistant"}},{"message":{"role":"assistant"}}]}`, "exactly one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			})
			defer done()
			if _, _, err := c.Chat(context.Background(), "m", nil, nil, ollama.Deterministic(8, 8192)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestChatMapsToolResultsToOpenAIShape(t *testing.T) {
	var gotReq struct {
		Messages []map[string]any `json:"messages"`
	}
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotReq)
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"-3 degrees"}}]}`))
	})
	defer done()

	call := ollama.ToolCall{ID: "call_9"}
	call.Function.Name = "get_weather"
	call.Function.Arguments = json.RawMessage(`{"city":"Oslo"}`)
	msgs := []ollama.Message{
		{Role: "user", Content: "weather?"},
		{Role: "assistant", Thinking: "checking", ToolCalls: []ollama.ToolCall{call}},
		{Role: "tool", ToolName: "get_weather", ToolCallID: "call_9", Content: "-3C"},
	}
	if _, _, err := c.Chat(context.Background(), "m", msgs, nil, ollama.Deterministic(64, 8192)); err != nil {
		t.Fatal(err)
	}
	if len(gotReq.Messages) != 3 {
		t.Fatalf("messages = %d", len(gotReq.Messages))
	}
	asst := gotReq.Messages[1]
	if asst["reasoning_content"] != "checking" {
		t.Fatal("Thinking must be sent back as reasoning_content - dropping it is the bug this exists to prevent")
	}
	tcs := asst["tool_calls"].([]any)
	fn := tcs[0].(map[string]any)["function"].(map[string]any)
	if _, isString := fn["arguments"].(string); !isString {
		t.Fatal("OpenAI wire format requires arguments as a string")
	}
	tool := gotReq.Messages[2]
	if tool["tool_call_id"] != "call_9" {
		t.Fatal("tool result must echo tool_call_id")
	}
}

func TestShowReadsCapabilitiesFromProps(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"build_info":"b6142-abc123","model_path":"/models/qwen3.gguf",` +
			`"chat_template_caps":{"supports_tools":true},"modalities":{"vision":true}}`))
	})
	defer done()
	mi, err := c.Show(context.Background(), "label")
	if err != nil {
		t.Fatal(err)
	}
	has := func(want string) bool {
		for _, x := range mi.Capabilities {
			if x == want {
				return true
			}
		}
		return false
	}
	if !has("tools") || !has("vision") || !has("completion") {
		t.Fatalf("capabilities = %v", mi.Capabilities)
	}
	if v := c.Version(context.Background()); v != "llama-server b6142-abc123" {
		t.Fatalf("version = %q", v)
	}
	if mi.Path != "/models/qwen3.gguf" {
		t.Fatalf("Path = %q, want the /props model_path so advise can read the GGUF", mi.Path)
	}
}

func TestAccelReadsDevicesAndSystemInfo(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"build_info":"b6142","system_info":"AVX = 1 | CUDA : ARCHS = 890",` +
			`"devices":[{"name":"NVIDIA RTX 4090","backend":"CUDA","type":"gpu"}]}`))
	})
	defer done()
	got := c.Accel(context.Background())
	if !strings.Contains(got, "CUDA") {
		t.Fatalf("Accel = %q, want a CUDA receipt from /props", got)
	}
}

func TestTagsKeepsBooleanCapsBesideReasoningEffortLevels(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"model_path":"/models/SmolLM2.gguf",` +
			`"chat_template_caps":{"supports_tools":true,"reasoning_effort_levels":["low","medium","high"]}}`))
	})
	defer done()
	tags, err := c.Tags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0].Name != "SmolLM2.gguf" {
		t.Fatalf("tags = %+v", tags)
	}
	hasTools := false
	for _, capability := range tags[0].Capabilities {
		if capability == "tools" {
			hasTools = true
		}
	}
	if !hasTools {
		t.Fatalf("capabilities = %v", tags[0].Capabilities)
	}
}

func TestNonBooleanToolCapDoesNotScanTheTemplate(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"model_path":"m.gguf","chat_template":"{% for tool in tools %}{% endfor %}",` +
			`"chat_template_caps":{"supports_tools":["low"]}}`))
	})
	defer done()
	mi, err := c.Show(context.Background(), "label")
	if err != nil {
		t.Fatal(err)
	}
	for _, capability := range mi.Capabilities {
		if capability == "tools" {
			t.Fatalf("a non-boolean supports_tools became a tool capability: %v", mi.Capabilities)
		}
	}
}

func TestShowFallsBackToTemplateScan(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"model_path":"m.gguf","chat_template":"{% for tool in tools %}...{% endfor %}"}`))
	})
	defer done()
	mi, _ := c.Show(context.Background(), "label")
	found := false
	for _, x := range mi.Capabilities {
		if x == "tools" {
			found = true
		}
	}
	if !found {
		t.Fatalf("template mentioning tools should report the capability, got %v", mi.Capabilities)
	}
}

func TestReachableUsesHealth(t *testing.T) {
	var path string
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"status":"ok"}`))
	})
	defer done()
	if !c.Reachable(context.Background()) {
		t.Fatal("healthy server must be reachable")
	}
	if path != "/health" {
		t.Fatalf("probed %s, want /health", path)
	}
}

func TestInspectionRejectsInvalidRequestAndMissingModelPath(t *testing.T) {
	bad := New()
	bad.BaseURL = "http://\n"
	if bad.Reachable(context.Background()) {
		t.Fatal("malformed base URL must not be reachable")
	}

	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"build_info":"b1"}`))
	})
	defer done()
	if _, err := c.Tags(context.Background()); err == nil || !strings.Contains(err.Error(), "missing model_path") {
		t.Fatalf("Tags error = %v", err)
	}
	if _, err := c.PS(context.Background()); err == nil || !strings.Contains(err.Error(), "missing model_path") {
		t.Fatalf("PS error = %v", err)
	}
}

func TestStopAllIsANoOpByConstruction(t *testing.T) {
	c := New()
	left, err := c.StopAll(context.Background())
	if err != nil || left != nil {
		t.Fatalf("single-model server: StopAll = %v, %v", left, err)
	}
}

func TestModelNameFromPath(t *testing.T) {
	for path, want := range map[string]string{
		"/models/qwen3-coder-30b-Q4_K_M.gguf": "qwen3-coder-30b-Q4_K_M.gguf",
		`C:\models\phi4.gguf`:                 "phi4.gguf",
		"bare.gguf":                           "bare.gguf",
	} {
		if got := modelName(props{ModelPath: path}); got != want {
			t.Errorf("modelName(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestTagsListsTheSingleServedModel(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"model_path":"/m/served.gguf"}`))
	})
	defer done()
	tags, err := c.Tags(context.Background())
	if err != nil || len(tags) != 1 || tags[0].Name != "served.gguf" {
		t.Fatalf("tags = %+v, %v", tags, err)
	}
	if !strings.Contains(strings.Join(tags[0].Capabilities, ","), "completion") {
		t.Fatalf("capabilities = %v", tags[0].Capabilities)
	}
}

func TestEffectiveContextReadsPropsReceipt(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/props" {
			t.Errorf("path = %s, want /props", r.URL.Path)
		}
		w.Write([]byte(`{"model_path":"/m/served.gguf","default_generation_settings":{"n_ctx":16384}}`))
	})
	defer done()

	got, observed, err := c.EffectiveContext(context.Background(), "served.gguf")
	if err != nil || !observed || got != 16384 {
		t.Fatalf("EffectiveContext = %d, %v, %v", got, observed, err)
	}
	running, err := c.PS(context.Background())
	if err != nil || len(running) != 1 || running[0].ContextLength != 16384 {
		t.Fatalf("PS context receipt = %+v, %v", running, err)
	}
}

func TestEffectiveContextPreservesMissingAndRejectsInvalidProps(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		wantErr string
	}{
		{"missing", `{"model_path":"/m/served.gguf","default_generation_settings":{}}`, ""},
		{"negative", `{"model_path":"/m/served.gguf","default_generation_settings":{"n_ctx":-1}}`, "negative"},
		{"malformed", `{`, "unexpected EOF"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			})
			defer done()
			got, observed, err := c.EffectiveContext(context.Background(), "served.gguf")
			if tc.wantErr == "" {
				if err != nil || observed || got != 0 {
					t.Fatalf("missing observation = %d, %v, %v", got, observed, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || observed || got != 0 {
				t.Fatalf("invalid observation = %d, %v, %v", got, observed, err)
			}
		})
	}
}

func TestGenerateRejectsMalformedAndIncompleteNativeFrames(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		wantText  string
		wantError string
	}{
		{
			name: "legitimate plain NDJSON",
			body: `{"content":"ok","stop":false}` + "\n" +
				`{"stop":true,"stop_type":"eos","timings":{"predicted_n":1,"predicted_ms":1}}` + "\n",
			wantText: "ok",
		},
		{name: "malformed SSE data", body: "data: {\n", wantError: "completion frame"},
		{name: "invalid prefix", body: "event: completion\n", wantError: "invalid frame prefix"},
		{name: "duplicate field", body: `data: {"stop":false,"stop":true}` + "\n", wantError: "duplicate JSON object name"},
		{name: "trailing JSON", body: `data: {"stop":true} {}` + "\n", wantError: "content after JSON frame"},
		{name: "early EOF", body: `data: {"content":"partial","stop":false}` + "\n", wantText: "partial", wantError: "before a terminal receipt"},
		{name: "done before receipt", body: "data: [DONE]\n", wantError: "before a terminal receipt"},
		{name: "data after receipt", body: `data: {"stop":true}` + "\n" + `data: {"content":"spoof"}` + "\n", wantError: "after the terminal frame"},
		{name: "negative slot state", body: `data: {"stop":true,"tokens_cached":-1}` + "\n", wantError: "negative metric"},
		{name: "negative reuse receipt", body: `data: {"stop":true,"timings":{"cache_n":-1}}` + "\n", wantError: "negative metric"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			})
			defer done()
			text, _, err := c.Generate(context.Background(), "m", "p", ollama.Deterministic(8, 8192))
			if text != tc.wantText {
				t.Fatalf("text = %q, want %q", text, tc.wantText)
			}
			if tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestSuccessfulJSONResponsesAreBoundedAndSingular(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		wantError string
	}{
		{"legitimate", `{"model_path":"m.gguf"}`, ""},
		{"duplicate field", `{"model_path":"a.gguf","model_path":"b.gguf"}`, "duplicate JSON object name"},
		{"trailing JSON", `{"model_path":"m.gguf"} {}`, "content after JSON frame"},
		{"oversized", `{"model_path":"m.gguf"}` + strings.Repeat(" ", maxNativeBody), "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			})
			defer done()
			_, err := c.Tags(context.Background())
			if tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestObserveSlots(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		wantSlots    int
		wantObserved bool
		wantErr      string
	}{
		{"valid slots array", http.StatusOK, `[{"id":0},{"id":1},{"id":2},{"id":3}]`, 4, true, ""},
		{"not found endpoint", http.StatusNotFound, `404 not found`, 0, false, ""},
		{"server error status", http.StatusInternalServerError, `internal error`, 0, false, "llama-server /slots returned HTTP 500"},
		{"malformed JSON", http.StatusOK, `[{"id":0},`, 0, false, "decode llama-server slots"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertObserveSlotsCase(t, tc.status, tc.body, tc.wantSlots, tc.wantObserved, tc.wantErr)
		})
	}
}

func assertObserveSlotsCase(t *testing.T, status int, body string, wantSlots int, wantObserved bool, wantErr string) {
	t.Helper()
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/slots" {
			t.Errorf("path = %s, want /slots", r.URL.Path)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	})
	defer done()
	slots, observed, err := c.ObserveSlots(context.Background())
	if wantErr == "" && err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
		t.Fatalf("error = %v, want substring %q", err, wantErr)
	}
	if slots != wantSlots {
		t.Fatalf("slots = %d, want %d", slots, wantSlots)
	}
	if observed != wantObserved {
		t.Fatalf("observed = %v, want %v", observed, wantObserved)
	}
}

func TestHardenedBoundsAndRedirects(t *testing.T) {
	if got := round(1e25, 2); math.IsNaN(got) || math.IsInf(got, 0) || got <= 0 {
		t.Fatalf("round overflowed: %v", got)
	}
	if got := round(math.NaN(), 2); got != 0 {
		t.Fatalf("round(NaN) = %v, want 0", got)
	}
	if err := validateCompletionFrame(completionResp{
		Timings: struct {
			CacheN      *int    `json:"cache_n"`
			PromptN     int     `json:"prompt_n"`
			PromptMS    float64 `json:"prompt_ms"`
			PredictedN  int     `json:"predicted_n"`
			PredictedMS float64 `json:"predicted_ms"`
		}{PromptMS: math.NaN()},
	}); err == nil {
		t.Fatal("accepted NaN prompt_ms in completion frame")
	}

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("client followed redirect")
	}))
	defer target.Close()
	redir := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer redir.Close()
	c := New()
	c.BaseURL = redir.URL
	if c.Reachable(context.Background()) {
		t.Fatal("New() client followed HTTP redirect")
	}

	oversized := "[" + strings.Repeat(" ", maxNativeBody) + "]"
	c2, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(oversized))
	})
	defer done()
	if _, _, err := c2.ObserveSlots(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("ObserveSlots did not reject oversized response: %v", err)
	}
}

func TestChatExtractsReasoningTokensAndPreservesZeroVsWrongShape(t *testing.T) {
	c, done := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"","reasoning_content":"deep thoughts"}}],"usage":{"prompt_tokens":6,"completion_tokens":16,"completion_tokens_details":{"reasoning_tokens":0}}}`))
	})
	defer done()
	msg, m, err := c.Chat(context.Background(), "m", []ollama.Message{{Role: "user", Content: "hi"}}, nil, ollama.Deterministic(32, 8192))
	if err != nil || !m.Truncated || msg.Thinking != "deep thoughts" || m.ThinkingChars != len("deep thoughts") || m.ReasoningTokens == nil || *m.ReasoningTokens != 0 {
		t.Fatalf("got msg=%+v m=%+v err=%v", msg, m, err)
	}

	c2, done2 := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":6,"completion_tokens":2,"completion_tokens_details":{"reasoning_tokens":"bad"}}}`))
	})
	defer done2()
	_, m2, err := c2.Chat(context.Background(), "m", []ollama.Message{{Role: "user", Content: "hi"}}, nil, ollama.Deterministic(32, 8192))
	if err != nil || m2.ReasoningTokens != nil {
		t.Fatalf("wrong-shape reasoning_tokens should stay nil: m2=%+v err=%v", m2, err)
	}
}
