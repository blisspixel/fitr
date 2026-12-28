package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShowPreservesThinkingControlsInJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"capabilities":["completion","thinking"],"thinking":{"values":["low","medium","high"],"default":"medium"},"details":{"family":"gptoss"}}`))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	info, err := client.Show(context.Background(), "gpt-oss:20b")
	if err != nil {
		t.Fatalf("Show: %v", err)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("Marshal ModelInfo: %v", err)
	}
	if !strings.Contains(string(raw), `"thinking":{"values":["low","medium","high"],"default":"medium"}`) {
		t.Fatalf("ModelInfo dropped advertised thinking controls: %s", raw)
	}
}

type showThinkingCase struct {
	name           string
	body           string
	wantNil        bool
	wantStatus     string
	wantResolved   string
	wantCannotOff  bool
	wantShowReject bool
}

func runShowThinkingCase(t *testing.T, tc showThinkingCase) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(tc.body))
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	info, err := client.Show(context.Background(), "test-model")
	if tc.wantShowReject {
		if err == nil {
			t.Fatalf("Show accepted malformed thinking controls %s", tc.body)
		}
		return
	}
	if err != nil {
		t.Fatalf("Show: %v", err)
	}
	if (info.Thinking == nil) != tc.wantNil {
		t.Fatalf("info.Thinking nil=%v, want %v", info.Thinking == nil, tc.wantNil)
	}
	if tc.wantNil {
		raw, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"thinking"`) {
			t.Fatalf("absent thinking was not omitted from JSON: %s", raw)
		}
	}
	res, err := ResolveThinking(info.Thinking, ThinkingBool(false))
	if err != nil {
		t.Fatalf("ResolveThinking: %v", err)
	}
	if res.Requested != "false" || res.Status != tc.wantStatus || res.Resolved != tc.wantResolved || res.CannotDisable != tc.wantCannotOff {
		t.Fatalf("ResolveThinking = %+v, want status=%q resolved=%q cannot_disable=%v",
			res, tc.wantStatus, tc.wantResolved, tc.wantCannotOff)
	}
}

func TestShowThinkingControlsOverMockHTTP(t *testing.T) {
	cases := []showThinkingCase{
		{
			name:          "gpt_oss_levels",
			body:          `{"capabilities":["completion","thinking"],"thinking":{"values":["low","medium","high"],"default":"medium"}}`,
			wantStatus:    ThinkingStatusResolved,
			wantResolved:  "low",
			wantCannotOff: true,
		},
		{
			name:          "qwen3_bool_controls",
			body:          `{"capabilities":["completion","thinking"],"thinking":{"values":[false,true],"default":true}}`,
			wantStatus:    ThinkingStatusResolved,
			wantResolved:  "false",
			wantCannotOff: false,
		},
		{
			name:          "non_thinking_renderer",
			body:          `{"capabilities":["completion"],"thinking":{"values":[false],"default":false}}`,
			wantStatus:    ThinkingStatusResolved,
			wantResolved:  "false",
			wantCannotOff: false,
		},
		{
			name:         "legacy_omitted_thinking",
			body:         `{"capabilities":["completion"]}`,
			wantNil:      true,
			wantStatus:   ThinkingStatusNotAdvertised,
			wantResolved: "",
		},
		{
			name:           "malformed_extra_member",
			body:           `{"capabilities":["completion"],"thinking":{"values":[false,true],"default":true,"budget":128}}`,
			wantShowReject: true,
		},
		{
			name:           "malformed_default_not_in_values",
			body:           `{"capabilities":["completion"],"thinking":{"values":["low","high"],"default":"medium"}}`,
			wantShowReject: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runShowThinkingCase(t, tc)
		})
	}
}

func TestResolveThinkingExplicitModesAndValidation(t *testing.T) {
	gptOSS := &ThinkingControls{
		Values:  []ThinkingValue{ThinkingLevel("low"), ThinkingLevel("medium"), ThinkingLevel("high")},
		Default: ThinkingLevel("medium"),
	}
	for _, tc := range []struct {
		req      ThinkingValue
		resolved string
		cannot   bool
	}{
		{ThinkingBool(false), "low", true},
		{ThinkingBool(true), "medium", false},
		{ThinkingLevel("low"), "low", false},
		{ThinkingLevel("medium"), "medium", false},
		{ThinkingLevel("high"), "high", false},
	} {
		got, err := ResolveThinking(gptOSS, tc.req)
		if err != nil {
			t.Fatalf("ResolveThinking(%s): %v", tc.req.Label(), err)
		}
		if got.Resolved != tc.resolved || got.CannotDisable != tc.cannot || got.Status != ThinkingStatusResolved {
			t.Fatalf("ResolveThinking(%s) = %+v, want resolved=%q cannot=%v", tc.req.Label(), got, tc.resolved, tc.cannot)
		}
	}
	if _, err := ResolveThinking(gptOSS, ThinkingLevel("extreme")); err == nil {
		t.Fatal("accepted unadvertised thinking level")
	}

	nonThink := &ThinkingControls{
		Values:  []ThinkingValue{ThinkingBool(false)},
		Default: ThinkingBool(false),
	}
	gotTrue, err := ResolveThinking(nonThink, ThinkingBool(true))
	if err != nil || gotTrue.Resolved != "false" {
		t.Fatalf("ResolveThinking(non-think, true) = (%+v, %v), want resolved=false", gotTrue, err)
	}

	// Bool false and string "false" are distinct types.
	if ThinkingBool(false).Equal(ThinkingLevel("false")) {
		t.Fatal("bool false compared equal to string \"false\"")
	}

	for _, bad := range []string{
		`null`, `[]`, `{}`,
		`{"values":[],"default":false}`,
		`{"values":[false,false],"default":false}`,
		`{"values":[false],"default":"false"}`,
		`{"values":[1],"default":1}`,
		`{"values":[""],"default":""}`,
		`{"values":["a b"],"default":"a b"}`,
		`{"values":["a","b","c","d","e","f","g","h","i"],"default":"a"}`,
		`{"values":[true],"default":true,"values":[false]}`,
		`{"values":[true],"default":true,"extra":1}`,
	} {
		var tc ThinkingControls
		if err := json.Unmarshal([]byte(bad), &tc); err == nil {
			t.Fatalf("UnmarshalJSON accepted malformed thinking controls %s", bad)
		}
	}
}

func FuzzDecodeThinkingControls(f *testing.F) {
	f.Add([]byte(`{"values":[false,true],"default":true}`))
	f.Add([]byte(`{"values":["low","medium","high"],"default":"medium"}`))
	f.Add([]byte(`{"values":[false],"default":false}`))
	f.Add([]byte(`{"values":[false],"default":"false"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		var tc ThinkingControls
		if err := json.Unmarshal(data, &tc); err != nil {
			return
		}
		if err := tc.Validate(); err != nil {
			t.Fatalf("decoded invalid ThinkingControls: %v", err)
		}
		if _, err := ResolveThinking(&tc, ThinkingBool(false)); err != nil {
			t.Fatalf("ResolveThinking(false) failed on valid controls: %v", err)
		}
	})
}
