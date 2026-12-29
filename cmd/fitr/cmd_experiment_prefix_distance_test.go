package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func makePrefixDistanceTestSplit(split string, warmupOK bool) []experiment.PrefixDistanceSample {
	iPtr := func(v int) *int { return &v }
	adjTTFT, adjBTTFT := 95.0, 220.0
	adjReused := iPtr(2048)
	if !warmupOK {
		adjTTFT, adjBTTFT, adjReused = 415.0, 355.0, nil
	}
	return []experiment.PrefixDistanceSample{
		{
			SampleID: split + "-a-0", Split: split, ConfigID: "cfg_a", Distance: 0,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 0,
			ReportedReusedTokens: adjReused, TTFTMS: adjTTFT, ProbeDurationMS: 400,
			TaskValid: true, CompletedValidWork: 1, MemoryPressure: "low",
		},
		{
			SampleID: split + "-b-0", Split: split, ConfigID: "cfg_b", Distance: 0,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 0,
			ReportedReusedTokens: adjReused, TTFTMS: adjBTTFT, ProbeDurationMS: 400,
			TaskValid: true, CompletedValidWork: 1, MemoryPressure: "low",
		},
		{
			SampleID: split + "-a-16", Split: split, ConfigID: "cfg_a", Distance: 16,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 32768,
			TTFTMS: 430, ProbeDurationMS: 500, TaskValid: true, CompletedValidWork: 1,
		},
		{
			SampleID: split + "-b-16", Split: split, ConfigID: "cfg_b", Distance: 16,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 32768,
			TTFTMS: 350, ProbeDurationMS: 500, TaskValid: true, CompletedValidWork: 1,
			MemoryPressure: "moderate",
		},
		{
			SampleID: split + "-a-ctrl", Split: split, ConfigID: "cfg_a", Distance: -1, IsControl: true,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 2048,
			ReportedReusedTokens: iPtr(0), TTFTMS: 420, ProbeDurationMS: 400,
			TaskValid: true, CompletedValidWork: 1, MemoryPressure: "low",
		},
		{
			SampleID: split + "-b-ctrl", Split: split, ConfigID: "cfg_b", Distance: -1, IsControl: true,
			InputBudgetTokens: 4096, OutputBudgetTokens: 256, InterveningTokens: 2048,
			ReportedReusedTokens: iPtr(0), TTFTMS: 360, ProbeDurationMS: 400,
			TaskValid: true, CompletedValidWork: 1, MemoryPressure: "low",
		},
	}
}

func writePrefixDistanceTestBundle(t *testing.T, warmupOK bool) string {
	t.Helper()
	bundle := experiment.PrefixDistanceBundle{
		Schema:                       experiment.PrefixDistanceBundleSchema,
		HostID:                       "local-host",
		OptInSyntheticText:           true,
		PrefixTokens:                 2048,
		InputBudgetTokens:            4096,
		OutputBudgetTokens:           256,
		NoAutoConfigChanges:          true,
		UncachedEvidenceDisqualified: true,
		Configs: []experiment.PrefixDistanceConfig{
			{ConfigID: "cfg_a", Qualified: true, UncachedEvidencePreserved: true},
			{ConfigID: "cfg_b", Qualified: true, UncachedEvidencePreserved: true},
		},
		Samples: append(makePrefixDistanceTestSplit("primary", warmupOK),
			makePrefixDistanceTestSplit("held_out", warmupOK)...),
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		t.Fatalf("marshal bundle: %v", err)
	}
	p := filepath.Join(t.TempDir(), "prefix_distance_bundle.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatalf("write bundle: %v", err)
	}
	return p
}

func TestCLIExperimentPrefixDistancePlanAndEval(t *testing.T) {
	outPlan := filepath.Join(t.TempDir(), "plan.json")
	out, code := captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{
			"plan", "--host", "workstation-1", "--config-a", "cfg_a", "--config-b", "cfg_b",
			"--prefix-tokens", "2048", "--opt-in-synthetic", "--out", outPlan, "--display", "plain",
		})
	})
	if code != exitOK {
		t.Fatalf("plan exit=%d, want 0", code)
	}
	if !strings.Contains(out, "prefix-reuse distance plan") || !strings.Contains(out, "plan_sha") {
		t.Fatalf("unexpected plan output:\n%s", out)
	}
	if _, err := os.Stat(outPlan); err != nil {
		t.Fatalf("expected plan file written: %v", err)
	}

	bundlePath := writePrefixDistanceTestBundle(t, true)
	jsonOut, code := captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{bundlePath, "--display", "json"})
	})
	if code != exitOK {
		t.Fatalf("eval observed exit=%d, want 0", code)
	}
	var report experiment.PrefixDistanceReport
	if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
		t.Fatalf("unmarshal report JSON: %v", err)
	}
	if report.Status != "observed" || !report.Primary.ReversalDetected {
		t.Fatalf("expected observed reversal, got %+v", report)
	}

	plainOut, code := captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{bundlePath, "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(plainOut, "crossover") || !strings.Contains(plainOut, "raw uncached evidence preserved") {
		t.Fatalf("unexpected plain output (code=%d):\n%s", code, plainOut)
	}
}

func TestCLIExperimentPrefixDistanceStopsAndUsage(t *testing.T) {
	helpOut, code := captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{"--help"})
	})
	if code != exitOK || !strings.Contains(helpOut, "prefix-distance") {
		t.Fatalf("help exit=%d output=%q", code, helpOut)
	}

	warmupBundle := writePrefixDistanceTestBundle(t, false)
	_, code = captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{warmupBundle, "--display", "plain"})
	})
	if code != exitUnresolved {
		t.Fatalf("warmup-indistinguishable bundle exit=%d, want %d", code, exitUnresolved)
	}

	_, code = captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{"plan", "--host", "h1", "--config-a", "a", "--config-b", "b"})
	})
	if code != exitUsage {
		t.Fatalf("missing --opt-in-synthetic exit=%d, want %d", code, exitUsage)
	}

	_, code = captureTopStdout(t, func() int {
		return cmdExperimentPrefixDistance([]string{filepath.Join(t.TempDir(), "missing.json")})
	})
	if code != exitError {
		t.Fatalf("missing bundle exit=%d, want %d", code, exitError)
	}
}
