package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func TestDepthRefusesLossyPlanInputs(t *testing.T) {
	for _, args := range [][]string{
		{"model", "--step-time-limit", "500ms"},
		{"model", "--targets", "2048,,32768"},
	} {
		_, _, code := captureCommandOutput(t, func() int { return runExperimentDepth(t.Context(), args) })
		if code != exitUsage {
			t.Errorf("%v: exit=%d, want usage", args, code)
		}
	}
}

func TestExperimentDepthAndABCLIPlanSealing(t *testing.T) {
	dir := t.TempDir()
	corpus := filepath.Join(dir, "corpus.txt")
	secret := "TOP_SECRET_CORPUS_TEXT"
	if err := os.WriteFile(corpus, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	depthPlanFile := filepath.Join(dir, "depth-plan.json")
	stdout, _, code := captureCommandOutput(t, func() int {
		return runExperimentDepth(t.Context(), []string{
			"qwen3:8b", "--targets", "2048,32768", "--content", corpus,
			"--step-time-limit", "2h", "--plan-out", depthPlanFile, "--display", "json",
		})
	})
	if code != exitOK || strings.Contains(stdout, secret) {
		t.Fatalf("depth CLI code=%d leaked=%v out=%s", code, strings.Contains(stdout, secret), stdout)
	}
	var dp experiment.DepthPlan
	if err := json.Unmarshal([]byte(stdout), &dp); err != nil || dp.Content.Kind != "real" {
		t.Fatalf("decode depth plan err=%v plan=%+v", err, dp)
	}

	// A/B CLI refuses differing digests and seals balanced order on matching digests.
	_, _, badCode := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{"--digest-a", "sha256:aaa", "--digest-b", "sha256:bbb"})
	})
	if badCode != exitUsage {
		t.Fatalf("differing digests exit=%d, want exitUsage", badCode)
	}

	abOut, _, okCode := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{
			"--a", "plain", "--b", "patched",
			"--digest-a", "sha256:same", "--digest-b", "sha256:same",
			"--depths", "0,32768", "--rounds", "4", "--seed", "7", "--display", "json",
		})
	})
	if okCode != exitOK {
		t.Fatalf("ab CLI exit=%d out=%s", okCode, abOut)
	}
	var abp experiment.ABPlan
	if err := json.Unmarshal([]byte(abOut), &abp); err != nil || len(abp.RoundOrder) != 4 {
		t.Fatalf("decode ab plan err=%v plan=%+v", err, abp)
	}
}

func TestExperimentABExpectedBuildSpaceSeparatedAndSealing(t *testing.T) {
	if !takesValue("--expected-build") {
		t.Fatal("--expected-build must be registered in takesValue")
	}
	dir := t.TempDir()
	baseOut, _, baseCode := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{
			"--a", "plain", "--b", "patched",
			"--digest-a", "sha256:same", "--digest-b", "sha256:same",
			"--depths", "0,32768", "--rounds", "4", "--seed", "7", "--display", "json",
		})
	})
	if baseCode != exitOK {
		t.Fatalf("base ab CLI exit=%d out=%s", baseCode, baseOut)
	}
	var basePlan experiment.ABPlan
	if err := json.Unmarshal([]byte(baseOut), &basePlan); err != nil {
		t.Fatal(err)
	}

	expPath := filepath.Join(dir, "expected-build.json")
	if err := os.WriteFile(expPath, []byte(`{"commit":"94be107","system_info_contains":["ROCm","gfx1151"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	abExpOut, _, abExpCode := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{
			"--a", "plain", "--b", "patched",
			"--digest-a", "sha256:same", "--digest-b", "sha256:same",
			"--depths", "0,32768", "--rounds", "4", "--seed", "7",
			"--expected-build", expPath, "--display", "json",
		})
	})
	if abExpCode != exitOK {
		t.Fatalf("ab CLI with --expected-build exit=%d out=%s", abExpCode, abExpOut)
	}
	var abpExp experiment.ABPlan
	if err := json.Unmarshal([]byte(abExpOut), &abpExp); err != nil || abpExp.ExpectedBuild == nil || abpExp.ExpectedBuild.Commit != "94be107" {
		t.Fatalf("expected sealed ExpectedBuild in ABPlan, err=%v plan=%+v", err, abpExp)
	}
	if abpExp.PlanSHA256 == basePlan.PlanSHA256 {
		t.Fatal("adding ExpectedBuild must change PlanSHA256")
	}
	abPlain, _, plainCode := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{
			"--digest-a", "sha256:same", "--digest-b", "sha256:same",
			"--expected-build", expPath, "--display", "plain",
		})
	})
	if plainCode != exitOK || !strings.Contains(abPlain, "94be107") {
		t.Fatalf("plain output with --expected-build code=%d out=%s", plainCode, abPlain)
	}
}

func TestExperimentDepthPlainAndExpectedBuildErrorPaths(t *testing.T) {
	dir := t.TempDir()
	plainDepth, _, code := captureCommandOutput(t, func() int {
		return runExperimentDepth(t.Context(), []string{"qwen3:8b", "--targets", "2048,8192", "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(plainDepth, "Depth ladder plan") || !strings.Contains(plainDepth, "synthetic") {
		t.Fatalf("plain depth output code=%d out=%s", code, plainDepth)
	}
	if _, _, badCode := captureCommandOutput(t, func() int {
		return runExperimentDepth(t.Context(), []string{"qwen3:8b", "--targets", "notanint"})
	}); badCode != exitUsage {
		t.Fatalf("bad targets code=%d, want exitUsage", badCode)
	}
	// Unknown JSON field in --expected-build must fail closed with exitUsage.
	badField := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badField, []byte(`{"commit":"abc","unknown_key":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, c := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{"--digest-a", "sha256:s", "--digest-b", "sha256:s", "--expected-build", badField})
	}); c != exitUsage {
		t.Fatalf("unknown expected-build field code=%d, want exitUsage", c)
	}
	// Empty --expected-build JSON object must fail with exitUsage.
	emptyExp := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(emptyExp, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, c := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{"--digest-a", "sha256:s", "--digest-b", "sha256:s", "--expected-build", emptyExp})
	}); c != exitUsage {
		t.Fatalf("empty expected-build code=%d, want exitUsage", c)
	}
	// Missing --expected-build file returns exitError.
	if _, _, c := captureCommandOutput(t, func() int {
		return runExperimentAB(t.Context(), []string{"--digest-a", "sha256:s", "--digest-b", "sha256:s", "--expected-build", filepath.Join(dir, "missing.json")})
	}); c != exitError {
		t.Fatalf("missing expected-build code=%d, want exitError", c)
	}
}
