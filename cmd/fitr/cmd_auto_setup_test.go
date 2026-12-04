package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/ollama"
)

func TestAutoSetupInterruptedApprovalDoesNotRequireInput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader, writer := io.Pipe()
	defer writer.Close()
	defer reader.Close()
	done := make(chan bool, 1)
	go func() { done <- approveAutoStarter(ctx, reader) }()
	cancel()
	select {
	case approved := <-done:
		if approved {
			t.Fatal("interrupt approved the download")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("interrupt left setup waiting for input")
	}
}

func TestAutoSetupReadOnlyStates(t *testing.T) {
	for _, tc := range []struct {
		name, tags, want string
		ram              float64
		manual           bool
		local, remote    int
	}{
		{name: "existing", tags: `{"models":[{"name":"real:tag"},{"name":"remote:tag","remote_host":"https://example.invalid"}]}`, ram: 32, want: "models_available", local: 1, remote: 1},
		{name: "empty", tags: `{"models":[]}`, ram: 8, want: "starter_available"},
		{name: "unknown memory", tags: `{"models":[]}`, want: "starter_memory_unresolved"},
		{name: "broken inventory", tags: `bad`, ram: 32, want: "inventory_unavailable"},
		{name: "configured", manual: true, want: "configured_runtime"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				switch r.Method + " " + r.URL.Path {
				case "GET /api/tags":
					fmt.Fprint(w, tc.tags)
				case "GET /api/version":
					fmt.Fprint(w, `{"version":"0.40.19"}`)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			client := &ollama.Client{BaseURL: server.URL, HTTP: server.Client()}
			view := inspectAutoSetup(t.Context(), client, device.Fingerprint{RAMGb: tc.ram}, false, tc.manual)
			stdout, _, code := captureCommandOutput(t, func() int {
				return completeAutoSetup(t.Context(), client, view, "json", false, false, nil)
			})
			var got autoSetupView
			err := json.Unmarshal([]byte(stdout), &got)
			if err != nil || code != exitOK || got.State != tc.want || len(got.Models) != tc.local || got.RemoteModels != tc.remote {
				t.Fatalf("setup: %d, %v, %+v", code, err, got)
			}
			if tc.manual && requests.Load() != 0 {
				t.Fatal("configured endpoint contacted")
			}
		})
	}
}

func TestAutoSetupRequiresApprovalAndVerifiedInventory(t *testing.T) {
	for _, tc := range []struct {
		name, answer, want string
		yes, listed        bool
		code, pulls        int
	}{
		{name: "blank declines", answer: "\n", want: "starter_available"},
		{name: "explicit answer", answer: "yes\n", listed: true, want: "starter_pulled", pulls: 1},
		{name: "flag", yes: true, listed: true, want: "starter_pulled", pulls: 1},
		{name: "missing from inventory", yes: true, want: "starter_pull_unverified", pulls: 1, code: exitError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pulls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST /api/pull":
					var body struct{ Model string }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != autoStarter {
						t.Errorf("pull payload: %+v %v", body, err)
					}
					pulls.Add(1)
					fmt.Fprintln(w, `{"status":"success"}`)
				case "POST /api/show":
					fmt.Fprint(w, `{}`)
				case "GET /api/tags":
					if tc.listed {
						fmt.Fprintf(w, `{"models":[{"name":%q}]}`, autoStarter)
					} else {
						fmt.Fprint(w, `{"models":[]}`)
					}
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			client := &ollama.Client{BaseURL: server.URL, HTTP: server.Client()}
			view := autoSetupView{State: "starter_available", Starter: autoStarter}
			mode := "json"
			if tc.answer != "" {
				mode = "plain"
			}
			stdout, _, code := captureCommandOutput(t, func() int {
				return completeAutoSetup(t.Context(), client, view, mode, tc.yes, tc.answer != "", strings.NewReader(tc.answer))
			})
			if code != tc.code || pulls.Load() != int32(tc.pulls) || (mode == "json" && !strings.Contains(stdout, tc.want)) {
				t.Fatalf("setup: %d, requests %d, %s", code, pulls.Load(), stdout)
			}
		})
	}
}
