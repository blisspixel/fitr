package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func stabilityTestDigest(label string) string {
	sum := sha256.Sum256([]byte(label))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func buildTestStabilityRuns(
	prov experiment.ToolStabilityProvenance,
	instances []experiment.ToolStabilityInstance,
	rotating, missingOne bool,
) []experiment.ToolStabilityRun {
	runs := make([]experiment.ToolStabilityRun, 0, 4)
	for r := range 4 {
		runID := fmt.Sprintf("run-%02d", r+1)
		outcomes := make([]experiment.ToolStabilityAttempt, 0, len(instances))
		for i, inst := range instances {
			if missingOne && r == 1 && i == 0 {
				continue
			}
			outcome := experiment.StabilityOutcomePass
			if (rotating && i == r) || (!rotating && i == 0) {
				outcome = experiment.StabilityOutcomeFail
			}
			outcomes = append(outcomes, experiment.ToolStabilityAttempt{
				InstanceID: inst.InstanceID, TaskID: inst.TaskID, Family: inst.Family,
				Need: inst.Need, Seed: inst.Seed, RequestSHA256: inst.RequestSHA256, Outcome: outcome,
			})
		}
		runs = append(runs, experiment.ToolStabilityRun{
			RunID: runID, ExecutionNonce: fmt.Sprintf("nonce-%02d", r+1),
			ReceiptSHA256: stabilityTestDigest("receipt:" + runID), Provenance: prov, Outcomes: outcomes,
		})
	}
	return runs
}

func writeTestStabilityBundle(t *testing.T, rotating bool, missingOne bool) string {
	t.Helper()
	prov := experiment.ToolStabilityProvenance{
		ArtifactDigest: stabilityTestDigest("artifact"), MachineKey: "linux-test-host",
		RuntimeProfile: "ollama-0.12.0", PromptTemplateSHA256: stabilityTestDigest("template"),
		SamplingDigest: stabilityTestDigest("sampling"), SeedSet: "cli-seedset",
		TaskSetSHA256: stabilityTestDigest("tasks"), SpecSHA256: stabilityTestDigest("spec"),
		ScorerSHA256: stabilityTestDigest("scorer"),
	}
	instances := make([]experiment.ToolStabilityInstance, 0, 8)
	for i := range 8 {
		id := fmt.Sprintf("inst-%02d", i)
		instances = append(instances, experiment.ToolStabilityInstance{
			InstanceID: id, TaskID: "tool-exact", Family: "tool_exact_args",
			Need: "tool_calling", Seed: uint64(50 + i), RequestSHA256: stabilityTestDigest("req:" + id),
		})
	}
	bundle := experiment.ToolStabilityBundle{
		Schema: experiment.ToolStabilityBundleSchema,
		Plan:   experiment.ToolStabilityPlan{Provenance: prov, ExpectedRuns: 4, Instances: instances},
		Runs:   buildTestStabilityRuns(prov, instances, rotating, missingOne),
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "stability.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCmdExperimentStabilityHelpUsageAndObservedViews(t *testing.T) {
	helpOut, helpCode := captureTopStdout(t, func() int { return cmdExperimentStability([]string{"--help"}) })
	if helpCode != exitOK || !strings.Contains(helpOut, "fitr experiment stability") {
		t.Fatalf("help exit=%d out=%s", helpCode, helpOut)
	}
	if code := cmdExperimentStability(nil); code != exitUsage {
		t.Fatalf("empty args exit=%d, want %d", code, exitUsage)
	}

	rotPath := writeTestStabilityBundle(t, true, false)
	plainOut, plainCode := captureTopStdout(t, func() int {
		return cmdExperimentStability([]string{"--display", "plain", rotPath})
	})
	if plainCode != exitOK || !strings.Contains(plainOut, "all-run pass: 4") || !strings.Contains(plainOut, "mixed instances:") {
		t.Fatalf("plain rotating exit=%d\n%s", plainCode, plainOut)
	}

	jsonOut, jsonCode := captureTopStdout(t, func() int {
		return cmdExperimentStability([]string{"--display", "json", rotPath})
	})
	if jsonCode != exitOK {
		t.Fatalf("json rotating exit=%d\n%s", jsonCode, jsonOut)
	}
	var report experiment.ToolStabilityReport
	if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
		t.Fatalf("unmarshal report: %v\n%s", err, jsonOut)
	}
	if report.AllRunPassCount != 4 || report.Mixed != 4 || !report.ObservedOnly || report.FutureReliabilityClaimed {
		t.Fatalf("unexpected json report: %+v", report)
	}
}

func TestCmdExperimentStabilityUnresolvedAndSavedRecordEvidenceGate(t *testing.T) {
	missingPath := writeTestStabilityBundle(t, false, true)
	out, code := captureTopStdout(t, func() int {
		return cmdExperimentStability([]string{"--display", "plain", missingPath})
	})
	if code != exitUnresolved || !strings.Contains(out, "unresolved reasons:") {
		t.Fatalf("missing outcome exit=%d, want %d\n%s", code, exitUnresolved, out)
	}

	// Saved fitr records hit the honest evidence gate with exit 4 (exitUnresolved).
	dir := t.TempDir()
	t.Setenv("FITR_RESULTS", dir)
	a := golden(t)
	a.Model, a.Scorecard.Model = "m-a", "m-a"
	a.SeedSet = "shared-tools"
	sealCurrentResult(t, a)
	b := golden(t)
	b.Model, b.Scorecard.Model = "m-a", "m-a"
	b.RunID = "distinct-run-id-2"
	b.SeedSet = "shared-tools"
	sealCurrentResult(t, b)
	pathA := writeReconciledResult(t, dir, "runA.json", a)
	pathB := writeReconciledResult(t, dir, "runB.json", b)
	recOut, recCode := captureTopStdout(t, func() int {
		return cmdExperimentStability([]string{"--display", "json", pathA, pathB})
	})
	if recCode != exitUnresolved || !strings.Contains(recOut, "without tool definitions") {
		t.Fatalf("saved records exit=%d, want %d\n%s", recCode, exitUnresolved, recOut)
	}
}
