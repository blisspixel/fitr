package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestVLLMCountersCLIUsesAnExplicitWindow(t *testing.T) {
	fixtures := filepath.Join("..", "..", "internal", "experiment", "testdata")
	before := filepath.Join(fixtures, "vllm-0340-before.prom")
	after := filepath.Join(fixtures, "vllm-0340-after.prom")
	deployment := "sha256:" + strings.Repeat("a", 64)
	arg := []string{"vllm-counters", before, after, "--model", "staging-qwen",
		"--deployment", deployment, "--before-at", "2026-12-05T02:39:38Z", "--after-at", "2026-12-05T02:39:44Z"}
	run := func(args []string) (string, int) {
		stdout, _, code := captureCommandOutput(t, func() int { return cmdExperiment(t.Context(), args) })
		return stdout, code
	}
	machine, code := run(append(append([]string(nil), arg...), "--display", "json"))
	var report vllmCounterView
	if err := json.Unmarshal([]byte(machine), &report); err != nil || code != exitOK ||
		report.Deployment != deployment || report.Continuity != "unverified" ||
		len(report.Observations) != 8 || report.Before.SHA256 == report.After.SHA256 {
		t.Fatalf("unexpected report: %d, %v, %s", code, err, machine)
	}
	for _, private := range []string{"staging-qwen", "vllm-0340-before.prom", "vllm-0340-after.prom"} {
		if strings.Contains(machine, private) {
			t.Errorf("report retained %s", private)
		}
	}
	t.Setenv("FITR_WIDTH", "40")
	plain, code := run(append(append([]string(nil), arg...), "--display", "plain"))
	if code != exitOK || !strings.Contains(plain, "5 to 8 (+3)") {
		t.Fatalf("plain report lost the observed count: %d, %s", code, plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if len([]rune(line)) > 40 {
			t.Errorf("plain row exceeded 40 columns: %q", line)
		}
	}
	arg[len(arg)-1] = "2026-12-05T02:39:37Z"
	if _, code := run(arg); code != exitUsage {
		t.Fatalf("reversed window returned %d", code)
	}
}
