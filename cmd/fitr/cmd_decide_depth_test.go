package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecideDepthReceipt(t *testing.T) {
	f := newTimingFixture(t)
	dir := t.TempDir()
	report, spec := filepath.Join(dir, "depth.json"), filepath.Join(dir, "decision.json")
	body, code := f.run(t, false, "--out", report)
	if code != 0 {
		t.Fatalf("depth exit %d", code)
	}
	for _, tc := range []struct {
		target int
		limit  float64
		code   int
	}{{4, .03, 0}, {4, .005, 3}, {8, 1, 4}} {
		raw := fmt.Sprintf(`{"schema":"fitr.decision.spec.v1","name":"prefill","evidence_level":"decide","requirements":[{"id":"cold","cold_prefill_seconds_at":{"target_tokens":%d,"max_seconds":%g,"content":"real"}}]}`, tc.target, tc.limit)
		if err := os.WriteFile(spec, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		out, stderr, got := captureCommandOutput(t, func() int {
			return cmdDecide(t.Context(), []string{"--depth-report", report, "--spec", spec, "--display", "json"})
		})
		if got != tc.code || !strings.Contains(out, "cold") {
			t.Fatalf("got %d want %d: %s %s", got, tc.code, out, stderr)
		}
	}
	for _, change := range [][2]string{{`"prefill_seconds":0.01`, `"prefill_seconds":0.02`}, {`"prompt_tokens":2`, `"prompt_tokens":null`}, {`"cached_tokens":0`, `"cached_tokens":1`}, {`"context":128`, `"context":127`}} {
		changed := strings.Replace(body, change[0], change[1], 1)
		if changed == body {
			t.Fatal(change)
		}
		if err := os.WriteFile(report, []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		_, _, got := captureCommandOutput(t, func() int { return cmdDecide(t.Context(), []string{"--spec", spec, "--depth-report", report}) })
		if got != exitError {
			t.Fatalf("changed receipt exit %d", got)
		}
	}
}

func TestTimingBuildMismatchBeforePrivateInput(t *testing.T) {
	f := newTimingFixture(t)
	spec := filepath.Join(t.TempDir(), "expected.json")
	if err := os.WriteFile(spec, []byte(`{"system_info_contains":["missing feature"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	out, code := f.run(t, true, "--expected-build", spec)
	if code != exitUnresolved || !strings.Contains(out, "build_expectation_unmet") || len(f.order) > 0 || f.tokenizeCalls.Load() != 0 {
		t.Fatal(out, code)
	}
}
