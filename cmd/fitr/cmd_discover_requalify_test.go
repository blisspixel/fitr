package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
)

func TestDiscoverRequalifyPrintsTheStaleClaim(t *testing.T) {
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	t.Setenv("FITR_RESULTS", filepath.Join(t.TempDir(), "absent-results"))
	path := writeRequalifyInput(t, requalifyDocument(t, "ollama 0.40.8"))
	output, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "plain"})
	})
	if code != exitUnresolved {
		t.Fatalf("exit %d, output %s", code, output)
	}
	for _, want := range []string{
		"fitr.requalification.v1",
		"valid artifact",
		"stale runtime changed runtime",
		"next fresh-confirmation runtime",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	if strings.Contains(output, "please upgrade") || strings.Contains(output, "pass") ||
		strings.Contains(output, "rerun") || strings.Contains(output, "fresh-confirmation artifact") {
		t.Fatalf("report carried a name, a pass, or the unaffected claim: %s", output)
	}
}

func TestDiscoverRequalifyJSONAndSilenceKeepTheExit(t *testing.T) {
	path := writeRequalifyInput(t, requalifyDocument(t, "ollama 0.40.8"))
	jsonOut, jsonCode := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "json"})
	})
	if jsonCode != exitUnresolved || !strings.Contains(jsonOut, `"schema": "fitr.requalification.v1"`) ||
		strings.Contains(jsonOut, `"pass"`) {
		t.Fatalf("json exit %d, output %s", jsonCode, jsonOut)
	}
	silent, silentCode := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "none"})
	})
	if silentCode != exitUnresolved || silent != "" {
		t.Fatalf("none exit %d, output %q", silentCode, silent)
	}
}

func TestDiscoverRequalifyAcceptsAnUnchangedInstallation(t *testing.T) {
	path := writeRequalifyInput(t, requalifyDocument(t, "ollama 0.40.7"))
	output, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(output, "valid runtime") || strings.Contains(output, "next ") {
		t.Fatalf("exit %d, output %s", code, output)
	}
}

func TestDiscoverRequalifyRejectsAMalformedDocument(t *testing.T) {
	body := []byte(`{"schema":"fitr.requalification-input.v1","schema":"fitr.requalification-input.v1","prior":{},"current":{},"claims":[{"id":"fit","depends_on":["artifact_digest"]}]}`)
	path := writeRequalifyInput(t, body)
	_, code := captureTopStderr(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "plain"})
	})
	if code != exitError {
		t.Fatalf("duplicate key exit = %d", code)
	}
	numeric := bytesReplacing(t, requalifyDocument(t, "ollama 0.40.7"), `"sha256:abc"`, `1`)
	path = writeRequalifyInput(t, numeric)
	_, code = captureTopStderr(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", path, "--display", "plain"})
	})
	if code != exitError {
		t.Fatalf("numeric identity exit = %d", code)
	}
}

func TestDiscoverRequalifyStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := writeRequalifyInput(t, requalifyDocument(t, "ollama 0.40.7"))
	output, code := captureTopStdout(t, func() int {
		return cmdDiscover(ctx, []string{"requalify", path, "--display", "plain"})
	})
	if code != exitInterrupt || output != "" {
		t.Fatalf("exit %d, output %q", code, output)
	}
}

func TestDiscoverRequalifyUsageDoesNotReadADocument(t *testing.T) {
	_, code := captureTopStderr(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify"})
	})
	if code != exitUsage {
		t.Fatalf("exit %d", code)
	}
	output, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{"requalify", "--help"})
	})
	if code != exitOK || !strings.Contains(output, "fitr discover requalify") {
		t.Fatalf("help exit %d, output %s", code, output)
	}
}

func requalifyDocument(t *testing.T, currentRuntime string) []byte {
	t.Helper()
	fact := func(value string) map[string]string {
		return map[string]string{"state": "observed", "value": value}
	}
	stack := func(runtime string) map[string]any {
		return map[string]any{
			"artifact_digest":   fact("sha256:abc"),
			"quant":             fact("Q4_K_M"),
			"runtime":           fact(runtime),
			"compute_backend":   fact("rocm"),
			"driver":            fact("amdgpu"),
			"os":                fact("linux"),
			"kernel":            fact("6.12.0"),
			"hardware":          fact("apu"),
			"effective_context": fact("2048"),
			"concurrency":       fact("1"),
			"residency":         fact("one-model"),
			"harness":           fact("none"),
		}
	}
	current := stack(currentRuntime)
	current["presentation"] = "narrow"
	current["model_name"] = "library-name"
	current["announcement"] = "please upgrade"
	encoded, err := json.Marshal(map[string]any{
		"schema":  "fitr.requalification-input.v1",
		"prior":   stack("ollama 0.40.7"),
		"current": current,
		"claims": []map[string]any{
			{"id": "artifact", "depends_on": []string{"artifact_digest"}},
			{"id": "runtime", "depends_on": []string{"runtime"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func writeRequalifyInput(t *testing.T, body []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "requalify.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func bytesReplacing(t *testing.T, body []byte, old, replacement string) []byte {
	t.Helper()
	if !strings.Contains(string(body), old) {
		t.Fatalf("fixture missing %s", old)
	}
	return []byte(strings.Replace(string(body), old, replacement, 1))
}

func writeSealedRequalifyRecord(t *testing.T, dir, name, model, runtimeVer string, effCtx int, observedCtx bool) (string, []byte) {
	t.Helper()
	rec := &record.Record{
		Model:     model,
		StartedAt: "2026-12-01T00:00:00Z",
		Level:     "quick",
		Profile:   "default",
		SeedSet:   "0123456789abcdef0123456789abcdef",
		Repeats:   1,
		NumCtx:    effCtx,
		Device: device.Fingerprint{
			OS:        "linux/amd64",
			GPU:       "RTX 4090",
			GPUDriver: "570.124",
			Runtime:   runtimeVer,
			Config:    map[string]string{"OLLAMA_NUM_PARALLEL": "1"},
		},
	}
	if observedCtx {
		c := effCtx
		rec.Memory = eval.MemoryResult{
			Outcome:          eval.OutcomePass,
			RequestedCtx:     effCtx,
			EffectiveCtx:     &c,
			ResidentGB:       6.0,
			ResidentBytes:    6 << 30,
			AcceleratorBytes: 6 << 30,
			PctOnGPU:         100,
		}
	} else {
		rec.Memory = eval.MemoryResult{
			Outcome:           eval.OutcomeSkipped,
			RequestedCtx:      effCtx,
			UnavailableReason: "runtime did not report effective context",
		}
	}
	rec.ModelMeta.Details.QuantizationLevel = "Q4_K_M"
	if err := prepareMockEvidence(rec); err != nil {
		t.Fatalf("prepareMockEvidence: %v", err)
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, raw
}

func TestDiscoverRequalifyRecordsPairValidAndOut(t *testing.T) {
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	dir := t.TempDir()
	priorPath, priorBefore := writeSealedRequalifyRecord(t, dir, "prior.json", "qwen3:8b", "ollama 0.40.7", 32768, true)
	samePath, sameBefore := writeSealedRequalifyRecord(t, dir, "same.json", "qwen3:8b", "ollama 0.40.7", 32768, true)

	outPath := filepath.Join(dir, "report.json")
	stdout, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{
			"requalify", "--prior", priorPath, "--current", samePath, "--out", outPath, "--display", "plain",
		})
	})
	if code != exitOK || !strings.Contains(stdout, "valid runtime") || strings.Contains(stdout, "next ") {
		t.Fatalf("identical records exit %d, output:\n%s", code, stdout)
	}
	if info, err := os.Stat(outPath); err != nil {
		t.Fatalf("--out missing: %v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("--out mode = %o, want 0600", info.Mode().Perm())
	}
	priorAfter, _ := os.ReadFile(priorPath)
	sameAfter, _ := os.ReadFile(samePath)
	if !bytes.Equal(priorBefore, priorAfter) || !bytes.Equal(sameBefore, sameAfter) {
		t.Fatal("discover requalify mutated input sealed records")
	}
}

func TestDiscoverRequalifyRecordsPairStaleUnresolvedAndBadArgs(t *testing.T) {
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	dir := t.TempDir()
	priorPath, _ := writeSealedRequalifyRecord(t, dir, "prior.json", "qwen3:8b", "ollama 0.40.7", 32768, true)
	samePath, _ := writeSealedRequalifyRecord(t, dir, "same.json", "qwen3:8b", "ollama 0.40.7", 32768, true)
	upgradedPath, _ := writeSealedRequalifyRecord(t, dir, "upgraded.json", "qwen3:8b", "ollama 0.40.8", 32768, true)
	unverifiedPath, _ := writeSealedRequalifyRecord(t, dir, "unverified.json", "qwen3:8b", "ollama 0.40.7", 32768, false)

	jsonOut, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{
			"requalify", "--prior", priorPath, "--current", upgradedPath,
			"--claim", "artifact:artifact_digest,quant",
			"--claim", "quality:artifact_digest,runtime,effective_context",
			"--json",
		})
	})
	var report decision.RequalificationReport
	if code != exitUnresolved || json.Unmarshal([]byte(jsonOut), &report) != nil {
		t.Fatalf("upgraded runtime exit %d, output:\n%s", code, jsonOut)
	}
	if len(report.Claims) != 2 || report.Claims[0].State != decision.RequalifyValid ||
		report.Claims[1].State != decision.RequalifyStale || report.Next == nil ||
		len(report.Next.Claims) != 1 || report.Next.Claims[0] != "quality" {
		t.Fatalf("unexpected upgraded report: %+v", report)
	}

	claimsFile := filepath.Join(dir, "claims.json")
	claimsBody := `{"schema":"fitr.requalification-claims.v1","claims":[{"id":"long_ctx","depends_on":["artifact_digest","effective_context"]}]}`
	if err := os.WriteFile(claimsFile, []byte(claimsBody), 0o600); err != nil {
		t.Fatal(err)
	}
	unresOut, code := captureTopStdout(t, func() int {
		return cmdDiscover(context.Background(), []string{
			"requalify", "--prior", priorPath, "--current", unverifiedPath, "--claims", claimsFile, "--display", "plain",
		})
	})
	if code != exitUnresolved || !strings.Contains(unresOut, "unresolved long_ctx unknown effective_context") {
		t.Fatalf("unobserved context exit %d, output:\n%s", code, unresOut)
	}

	for _, badArgs := range [][]string{
		{"requalify", "--prior", priorPath},
		{"requalify", "--prior", priorPath, "--current", samePath, "--display", "plain", "--json"},
		{"requalify", "--prior", priorPath, "--current", samePath, "--claim", "badformat"},
		{"requalify", "--prior", priorPath, "--current", samePath, "extra-pos.json"},
	} {
		_, badCode := captureTopStderr(t, func() int {
			return cmdDiscover(context.Background(), badArgs)
		})
		if badCode == exitOK {
			t.Fatalf("expected non-zero exit for bad args %v", badArgs)
		}
	}
}
