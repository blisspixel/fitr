package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkloadPlanNeverStoresRawDeviceKey(t *testing.T) {
	backend := &runIntegrationBackend{digest: integrationDigest()}
	resolved, err := resolveRunModel(t.Context(), backend, "model")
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
	resolved, err := resolveRunModel(t.Context(), backend, "model")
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
	resolved, err := resolveRunModel(t.Context(), backend, "model")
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
