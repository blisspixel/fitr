package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func TestExperimentDepthAndABCLIPlanSealing(t *testing.T) {
	dir := t.TempDir()
	corpus := filepath.Join(dir, "corpus.txt")
	secret := "TOP_SECRET_CORPUS_TEXT"
	if err := os.WriteFile(corpus, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	depthPlanFile := filepath.Join(dir, "depth-plan.json")
	stdout, _, code := captureCommandOutput(t, func() int {
		return cmdExperimentDepth([]string{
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
		return cmdExperimentAB([]string{"--digest-a", "sha256:aaa", "--digest-b", "sha256:bbb"})
	})
	if badCode != exitUsage {
		t.Fatalf("differing digests exit=%d, want exitUsage", badCode)
	}

	abOut, _, okCode := captureCommandOutput(t, func() int {
		return cmdExperimentAB([]string{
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
