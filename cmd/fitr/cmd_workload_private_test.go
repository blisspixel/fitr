package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/blisspixel/fitr/internal/lock"
)

func TestWorkloadHoldsSharedEvaluationLockOnlyForLiveCommands(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP", "FITR_RESULTS"} {
		t.Setenv(key, root)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)
	lease, err := lock.Acquire("eval", "another fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lease.Release() }()
	for _, name := range []string{"policy-repair", "pi-workspace"} {
		stderr, code := captureTopStderr(t, func() int {
			return cmdExperiment(t.Context(), []string{"workload", "example", "--backend", "ollama", "--workflow", name})
		})
		if code != exitError || calls.Load() != 0 || !strings.Contains(stderr, "active evaluation") {
			t.Errorf("%s contacted backend while busy or gave no remedy: code=%d calls=%d %s", name, code, calls.Load(), stderr)
		}
	}
	path := filepath.Join("..", "..", "internal", "workload", "testdata", "pi-file-only-v1.json")
	if code := cmdExperiment(t.Context(), []string{"workload", path, "--display", "none"}); code != exitOK {
		t.Fatal("an active evaluation blocked offline replay")
	}
}

func TestFileOnlyWorkspaceExplainsRerun(t *testing.T) {
	path := filepath.Join("..", "..", "internal", "workload", "testdata", "pi-file-only-v1.json")
	text, code := captureTopStdout(t, func() int {
		return cmdExperiment(t.Context(), []string{"workload", path, "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(text, "historical") || !strings.Contains(text, "Rerun pi-workspace") ||
		strings.Contains(text, "wait for the result") {
		t.Fatalf("historical receipt lost its boundary: %s", text)
	}
}

func TestWorkloadPlanNeverStoresRawDeviceKey(t *testing.T) {
	backend := &runIntegrationBackend{digest: integrationDigest()}
	resolved, err := resolveModelIdentity(t.Context(), backend, "model", allowLocalHash)
	if err != nil {
		t.Fatal(err)
	}
	for _, workflow := range []string{"policy-repair", "pi-workspace"} {
		plan, err := newWorkloadPlan(resolved.Identity, "private-host|gpu|driver|runtime", workloadCommand{workflow: workflow, trials: 3, turns: 12, timeout: 45, ctx: 8192})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(plan.Plan.DeviceKey, "private-host") || !strings.HasPrefix(plan.Plan.DeviceKey, "sha256:") {
			t.Errorf("raw fingerprint in %s plan", workflow)
		}
	}
}

func TestWorkloadExplicitDefaultsStillChangeReplayIntent(t *testing.T) {
	for _, flag := range []string{"--ctx=8192", "--backend=auto", "--n=3", "--max-turns=12", "--timeout=180", "--window-trials=0", "--pull=false"} {
		code := cmdExperimentWorkload(t.Context(), []string{"missing.json", flag})
		if code != exitUsage {
			t.Errorf("reopen with %s reached file loading (exit %d)", flag, code)
		}
	}
	cmd, _, ok := parseWorkloadCommand([]string{"model", "--workflow", "pi-workspace", "--max-turns", "12"})
	if !ok {
		t.Fatal("parse")
	}
	if code, _ := rejectWorkloadSelection(cmd); code != exitUsage {
		t.Fatal("ignored explicit turn limit on pinned driver")
	}
}

func TestWorkloadShowsWhyAndWhatToDo(t *testing.T) {
	backend := &runIntegrationBackend{digest: integrationDigest()}
	resolved, err := resolveModelIdentity(t.Context(), backend, "model", allowLocalHash)
	if err != nil {
		t.Fatal(err)
	}
	cmd, _, _ := parseWorkloadCommand([]string{"model", "--workflow", "pi-workspace"})
	s, err := newWorkloadPlan(resolved.Identity, "device", cmd)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Run(t.Context(), backend)
	if err != nil {
		t.Fatal(err)
	}
	data, err := b.JSON()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"workload", path, "--display", "plain"}, exitGates, []string{"corrected_fact", "single_effect", "failed checks"}},
		{[]string{"coverage", "--workflows", "policy-repair,pi-workspace", path, "--display", "plain"}, exitUnresolved, []string{"corrected_fact", "3 rejected", "next", "3 planned"}},
		{[]string{"coverage", "--workflows", "policy-repair,pi-workspace", path, "--display", "json"}, exitUnresolved, []string{"corrected_fact", "next_action", "failed_checks"}},
	} {
		out, code := captureTopStdout(t, func() int { return cmdExperiment(t.Context(), tc.args) })
		if code != tc.code {
			t.Fatalf("exit=%d want %d", code, tc.code)
		}
		if strings.Contains(out, "failed checkscorrected_fact") {
			t.Error("no separation between label and value")
		}
		for _, want := range tc.want {
			if !strings.Contains(out, want) {
				t.Errorf("%v missing %q", tc.args, want)
			}
		}
	}
}

func TestCoverageCommandValidatesSignedWindows(t *testing.T) {
	backend := &runIntegrationBackend{digest: integrationDigest()}
	resolved, err := resolveModelIdentity(t.Context(), backend, "model", allowLocalHash)
	if err != nil {
		t.Fatal(err)
	}
	cmd, code, ok := parseWorkloadCommand([]string{"model", "--window-trials", "2", "-n", "4"})
	if !ok || code != 0 || cmd.window != 2 {
		t.Fatalf("window flag: %+v", cmd)
	}
	s, err := newWorkloadPlan(resolved.Identity, "device", cmd)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Run(t.Context(), backend)
	if err != nil {
		t.Fatal(err)
	}
	data, err := b.JSON()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bundle.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"json", "plain"} {
		out, code := captureTopStdout(t, func() int {
			return cmdExperiment(t.Context(), []string{"coverage", path, "--workflows", "policy-repair,pi-workspace", "--display", mode})
		})
		if code != exitUnresolved || !strings.Contains(out, "pi-workspace") || !strings.Contains(out, "fallback") {
			t.Fatalf("code %d: %s", code, out)
		}
	}
	if code := reopenWorkloadBundle(path, cmd); code != exitUsage {
		t.Fatal("resegmented a signed plan")
	}
}
