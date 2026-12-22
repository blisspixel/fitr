package llamaserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestProbeGrammarSupportResponses(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantOK    bool
		wantError bool
	}{
		{
			name:   "supported",
			status: http.StatusOK,
			body:   `{"content":"}","stop":true,"stop_type":"limit","truncated":false,"tokens_evaluated":1,"tokens_predicted":1,"timings":{"prompt_n":1,"predicted_n":1}}`,
			wantOK: true,
		},
		{name: "bad request", status: http.StatusBadRequest, body: `{"error":"unsupported"}`},
		{name: "not found", status: http.StatusNotFound, body: `{}`},
		{name: "unprocessable", status: http.StatusUnprocessableEntity, body: `{}`},
		{name: "not implemented", status: http.StatusNotImplemented, body: `{}`},
		{name: "internal error", status: http.StatusInternalServerError, body: `oops`, wantError: true},
		{name: "incomplete json", status: http.StatusOK, body: `{"content":"}","stop":false}`, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sawSchema bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req map[string]any
				_ = json.NewDecoder(r.Body).Decode(&req)
				_, sawSchema = req["json_schema"]
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			c := New()
			c.BaseURL = srv.URL
			ok, err := c.ProbeGrammarSupport(context.Background(), ollama.Deterministic(1, 4096))
			if !sawSchema {
				t.Fatal("probe did not attach json_schema")
			}
			if tc.wantError {
				if err == nil || ok {
					t.Fatalf("got ok=%v err=%v, want error", ok, err)
				}
				return
			}
			if err != nil || ok != tc.wantOK {
				t.Fatalf("got ok=%v err=%v, want ok=%v nil", ok, err, tc.wantOK)
			}
		})
	}
}

func TestCompleteTokenIDsWithSchemaPayloadAndUnsupported(t *testing.T) {
	var seenSchemas []bool
	rejectSchema := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		_, hasSchema := req["json_schema"]
		seenSchemas = append(seenSchemas, hasSchema)
		if hasSchema && rejectSchema {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req["cache_prompt"] != false || req["stream"] != false {
			t.Fatalf("unexpected sampling control: %+v", req)
		}
		_, _ = w.Write([]byte(`{"content":"{\"a\":1}","stop":true,"stop_type":"eos","truncated":false,"tokens_evaluated":2,"tokens_predicted":4,"timings":{"prompt_n":2,"predicted_n":4,"predicted_ms":50.0,"cache_n":0}}`))
	}))
	defer srv.Close()

	c := New()
	c.BaseURL = srv.URL
	samp := ollama.Deterministic(64, 4096)

	if _, err := c.CompleteTokenIDsWithSchema(context.Background(), nil, nil, samp); err == nil {
		t.Fatal("empty token sequence must fail")
	}
	comp, err := c.CompleteTokenIDsWithSchema(context.Background(), []int{1, 2}, nil, samp)
	if err != nil || comp.PredictedCount != 4 {
		t.Fatalf("unconstrained call = %+v err=%v", comp, err)
	}
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties":           map[string]any{"a": map[string]any{"type": "integer"}},
		"required":             []string{"a"},
	}
	comp, err = c.CompleteTokenIDsWithSchema(context.Background(), []int{1, 2}, schema, samp)
	if err != nil || comp.Content != `{"a":1}` {
		t.Fatalf("constrained call = %+v err=%v", comp, err)
	}
	rejectSchema = true
	if _, err := c.CompleteTokenIDsWithSchema(context.Background(), []int{1, 2}, schema, samp); !errors.Is(err, ErrGrammarUnsupported) {
		t.Fatalf("rejected constrained call err = %v, want ErrGrammarUnsupported", err)
	}
	if len(seenSchemas) != 3 || seenSchemas[0] || !seenSchemas[1] || !seenSchemas[2] {
		t.Fatalf("unexpected schema presence sequence: %v", seenSchemas)
	}
}
