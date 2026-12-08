package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/listen"
)

func TestTuneOwnershipReadOnlyAndNoMutateContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	stdout, _, code := captureCommandOutput(t, func() int {
		return cmdTune(context.Background(), []string{"--ownership", "--endpoint", srv.URL, "--no-mutate", "--display", "json"})
	})
	if code != exitOK {
		t.Fatalf("cmdTune --ownership exit=%d, want 0; out=%s", code, stdout)
	}
	var rep listen.OwnershipReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode ownership JSON: %v\nout=%s", err, stdout)
	}
	if rep.Schema != listen.OwnershipReportSchema {
		t.Fatalf("schema = %q, want %q", rep.Schema, listen.OwnershipReportSchema)
	}
	if rep.Mutates {
		t.Fatalf("ownership report must never mutate")
	}
	if !rep.LocalEndpoint {
		t.Fatalf("expected loopback httptest server to be marked local_endpoint")
	}
}

func TestTuneAndApplyRefuseNoMutateFalse(t *testing.T) {
	_, stderr, code := captureCommandOutput(t, func() int {
		return cmdTune(context.Background(), []string{"--no-mutate=false"})
	})
	if code != exitUsage || !strings.Contains(stderr, "print-only") {
		t.Fatalf("cmdTune --no-mutate=false exit=%d stderr=%q", code, stderr)
	}

	_, stderr, code = captureCommandOutput(t, func() int {
		return cmdApply(context.Background(), []string{"--no-mutate=false"})
	})
	if code != exitUsage || !strings.Contains(stderr, "print-only") {
		t.Fatalf("cmdApply --no-mutate=false exit=%d stderr=%q", code, stderr)
	}
}
