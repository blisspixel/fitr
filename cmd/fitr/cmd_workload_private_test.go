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
