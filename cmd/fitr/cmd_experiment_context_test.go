package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/contextquality"
)

func sealTestTokenConditionPlanCLI(t *testing.T, dir, pos string) (contextquality.TokenConditionPlan, string) {
	t.Helper()
	digest := func(ch string) string { return "sha256:" + strings.Repeat(ch, 64) }
	outPath := filepath.Join(dir, "plan-"+pos+".json")
	stdout, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"context",
			"--target-tokens", "64000", "--family", "indirect_retrieval", "--position", pos, "--seed", "7",
			"--generation-reserve", "512", "--reasoning-reserve", "128", "--window-tokens", "66000",
			"--artifact", digest("a"), "--quant", "Q4_K_M", "--template-digest", digest("b"),
			"--accounting-source", "native", "--runtime-build", "llama-b12359",
			"--endpoint-identity", digest("c"), "--device-key", digest("d"), "--kv", "f16",
			"--plan-out", outPath, "--display", "plain",
		})
	})
	if code != exitOK || !strings.Contains(stdout, "fitr.context-token-account.v2") || !strings.Contains(stdout, "position="+pos) {
		t.Fatalf("seal %s exit %d output:\n%s", pos, code, stdout)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := contextquality.DecodeTokenConditionPlan(raw)
	if err != nil {
		t.Fatalf("DecodeTokenConditionPlan %s: %v", pos, err)
	}
	return plan, outPath
}

func TestExperimentContextConditionSealPositionsCLI(t *testing.T) {
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	dir := t.TempDir()
	digests := make(map[string]string, 3)
	for _, pos := range []string{"beginning", "middle", "end"} {
		plan, outPath := sealTestTokenConditionPlanCLI(t, dir, pos)
		if info, err := os.Stat(outPath); err != nil {
			t.Fatalf("missing plan-out %s: %v", outPath, err)
		} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatalf("plan-out mode = %o, want 0600", info.Mode().Perm())
		}
		digests[pos] = plan.PlanSHA256
	}
	if digests["beginning"] == digests["middle"] || digests["middle"] == digests["end"] {
		t.Fatalf("beginning/middle/end plans collided: %+v", digests)
	}
	_, badTargetCode := captureTopStderr(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"context", "--target-tokens", "64K", "--plan-out", filepath.Join(dir, "bad.json"),
		})
	})
	if badTargetCode != exitUsage {
		t.Fatalf("64K target exit = %d, want %d", badTargetCode, exitUsage)
	}
	helpOut, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "condition", "--help"})
	})
	if code != exitOK || !strings.Contains(helpOut, "fitr.context-token-account.v2") {
		t.Fatalf("help exit %d output:\n%s", code, helpOut)
	}
}

func writeConditionTestBundle(t *testing.T, dir, name string, plan contextquality.TokenConditionPlan, o contextquality.ConditionObservationSet) string {
	t.Helper()
	enforced := 66000
	b := contextquality.TokenConditionBundle{
		Schema: contextquality.TokenConditionBundleSchema, Plan: plan,
		Observations: o, EnforcedWindowTokens: &enforced,
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExperimentContextConditionEvaluateBundlesCLI(t *testing.T) {
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	dir := t.TempDir()
	middlePlan, _ := sealTestTokenConditionPlanCLI(t, dir, "middle")
	obs := contextquality.ConditionObservationSet{}
	for _, c := range middlePlan.Cases {
		p, o := 64000, 128
		obs.Cases = append(obs.Cases, contextquality.ConditionObservation{
			CaseID: c.ID, Outcome: contextquality.CasePass, PayloadTokens: &p, OverheadTokens: &o,
		})
	}

	goodPath := writeConditionTestBundle(t, dir, "good.json", middlePlan, obs)
	jsonOut, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "--evaluate", goodPath, "--display", "json"})
	})
	var gotRep contextquality.ConditionReport
	if code != exitOK || json.Unmarshal([]byte(jsonOut), &gotRep) != nil || gotRep.State != contextquality.TokenQualified {
		t.Fatalf("evaluate good json exit %d output:\n%s", code, jsonOut)
	}
	plainOut, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "--evaluate", goodPath, "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(plainOut, "QUALIFIED") || !strings.Contains(plainOut, "answer_absent") {
		t.Fatalf("evaluate good plain exit %d output:\n%s", code, plainOut)
	}

	failObs := obs.Clone()
	failObs.Cases[3].Outcome = contextquality.CaseQualityFailed
	_, code = captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "--evaluate", writeConditionTestBundle(t, dir, "fail.json", middlePlan, failObs), "--display", "plain"})
	})
	if code != exitGates {
		t.Fatalf("quality failure exit = %d, want %d", code, exitGates)
	}

	mismatchObs := obs.Clone()
	altLen := 64200
	mismatchObs.Cases[2].PayloadTokens = &altLen
	mismatchOut, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "--evaluate", writeConditionTestBundle(t, dir, "mismatch.json", middlePlan, mismatchObs), "--display", "plain"})
	})
	if code != exitUnresolved || !strings.Contains(mismatchOut, "REFUSED") {
		t.Fatalf("mismatched lengths exit %d output:\n%s", code, mismatchOut)
	}

	collapsedObs := obs.Clone()
	collapsedObs.Cases = collapsedObs.Cases[:len(collapsedObs.Cases)-1]
	_, code = captureTopStderr(t, func() int {
		return cmdExperiment(context.Background(), []string{"context", "--evaluate", writeConditionTestBundle(t, dir, "collapsed.json", middlePlan, collapsedObs), "--display", "plain"})
	})
	if code != exitError {
		t.Fatalf("collapsed denominator exit = %d, want %d", code, exitError)
	}
}
