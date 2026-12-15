package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/ollama"
)

type fakePrefixBackend struct {
	effectiveCtx int
	effectiveObs bool
	chatCalls    int
	failPrefixed bool
	prefixMarker string
}

func (f *fakePrefixBackend) Name() string                   { return "llama-server" }
func (f *fakePrefixBackend) URL() string                    { return "http://127.0.0.1:8080" }
func (f *fakePrefixBackend) Version(context.Context) string { return "b12774" }
func (f *fakePrefixBackend) Reachable(context.Context) bool { return true }
func (f *fakePrefixBackend) Tags(context.Context) ([]ollama.ModelInfo, error) {
	return nil, nil
}
func (f *fakePrefixBackend) Show(context.Context, string) (ollama.ModelInfo, error) {
	return ollama.ModelInfo{}, nil
}
func (f *fakePrefixBackend) PS(context.Context) ([]ollama.RunningModel, error) { return nil, nil }
func (f *fakePrefixBackend) StopAll(context.Context) ([]string, error)         { return nil, nil }
func (f *fakePrefixBackend) Generate(context.Context, string, string, ollama.Sampling) (string, ollama.Metrics, error) {
	return "", ollama.Metrics{}, nil
}
func (f *fakePrefixBackend) EffectiveContext(context.Context, string) (int, bool, error) {
	return f.effectiveCtx, f.effectiveObs, nil
}
func (f *fakePrefixBackend) Chat(_ context.Context, _ string, msgs []ollama.Message, _ []ollama.Tool, _ ollama.Sampling) (ollama.Message, ollama.Metrics, error) {
	f.chatCalls++
	content := msgs[0].Content
	isPrefixed := strings.Contains(content, f.prefixMarker)
	metrics := ollama.Metrics{}
	if isPrefixed {
		metrics.CacheKnown = true
		metrics.CachedTokens = 4096
		if f.failPrefixed {
			return ollama.Message{Role: "assistant", Content: "I forgot to call the tool"}, metrics, nil
		}
	}
	// Reply cleanly to tool_args_exact by extracting quoted canonical values from prompt.
	inst := eval.Generate(eval.CheckSpec{
		ID: "tool_args_exact", Kind: "check", Need: "tool_calling", Family: "tool_args_exact", NumPredict: 512,
	}, 7)
	_, argsJSON, _ := strings.Cut(inst.Canon, " ")
	var tc ollama.ToolCall
	tc.Function.Name = "apply_exact_patch"
	tc.Function.Arguments = json.RawMessage(argsJSON)
	return ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{tc}}, metrics, nil
}

func TestExperimentPrefixRefusesOversizeBeforeInference(t *testing.T) {
	dir := t.TempDir()
	prefixFile := filepath.Join(dir, "corpus.txt")
	const secret = "PRIVATE_CORPUS_SENTINEL_DO_NOT_LEAK"
	if err := os.WriteFile(prefixFile, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	b := &fakePrefixBackend{effectiveCtx: 4096, effectiveObs: true, prefixMarker: secret}
	spec, err := eval.SealPrefixPair([]byte(secret), 4000, 512, 512, 8192)
	if err != nil {
		t.Fatal(err)
	}
	opts := prefixExperimentOptions{model: "qwen3:8b", prefixTokens: 4000, ctxTokens: 8192, repeats: 1, seed: 7}
	_, err = runPairedPrefixExperiment(context.Background(), b, opts, spec, []byte(secret), []string{"tool_args_exact"})
	if err == nil {
		t.Fatal("expected refusal when verified effective_ctx (4096) cannot hold prefix + task + output")
	}
	if b.chatCalls != 0 {
		t.Fatalf("Chat called %d times, want 0 (must refuse before request)", b.chatCalls)
	}
}

func TestExperimentPrefixPairedCellsRegressionAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	prefixFile := filepath.Join(dir, "corpus.txt")
	outFile := filepath.Join(dir, "report.json")
	const secret = "PRIVATE_CORPUS_SECRET_987654321"
	if err := os.WriteFile(prefixFile, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	b := &fakePrefixBackend{effectiveCtx: 16384, effectiveObs: true, failPrefixed: true, prefixMarker: secret}
	spec, err := eval.SealPrefixPair([]byte(secret), 4096, 512, 512, 16384)
	if err != nil {
		t.Fatal(err)
	}
	opts := prefixExperimentOptions{model: "qwen3:8b", prefixTokens: 4096, ctxTokens: 16384, repeats: 1, seed: 7}
	report, err := runPairedPrefixExperiment(context.Background(), b, opts, spec, []byte(secret), []string{"tool_args_exact"})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Families) != 1 {
		t.Fatalf("families = %d, want 1", len(report.Families))
	}
	cell := report.Families[0]
	if cell.ShortPass != 1 || cell.ShortTotal != 1 || cell.PrefixedPass != 0 || cell.PrefixedTotal != 1 {
		t.Fatalf("unexpected paired cell counts: %+v", cell)
	}
	if !cell.PrefixedRegression || len(report.Regressed) != 1 || report.Regressed[0] != "tool_args_exact" {
		t.Fatalf("expected visible prefixed regression, got cell=%+v regressed=%v", cell, report.Regressed)
	}
	if cell.PrefixedCachedToks == nil || *cell.PrefixedCachedToks != 4096 {
		t.Fatalf("expected prefixed_cached_tokens=4096, got %v", cell.PrefixedCachedToks)
	}
	if code := finishPrefixReport(report, outFile, "none"); code != exitOK {
		t.Fatalf("finishPrefixReport = %d, want 0", code)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatal("prefix text leaked into saved report JSON")
	}
}

func TestExperimentPrefixPlanOnlyPrivacy(t *testing.T) {
	dir := t.TempDir()
	prefixFile := filepath.Join(dir, "corpus.txt")
	planOut := filepath.Join(dir, "plan.json")
	const secret = "PRIVATE_CORPUS_PLAN_ONLY_SECRET"
	if err := os.WriteFile(prefixFile, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	code := cmdExperiment(context.Background(), []string{
		"prefix", "qwen3:8b",
		"--prefix-content", prefixFile,
		"--prefix-tokens", "4096",
		"--ctx", "16384",
		"--families", "tool_args_exact,tool_result_injection",
		"--plan-only",
		"--out", planOut,
		"--display", "none",
	})
	if code != exitOK {
		t.Fatalf("cmdExperiment prefix --plan-only = %d, want 0", code)
	}
	planRaw, err := os.ReadFile(planOut)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(planRaw), secret) {
		t.Fatal("prefix text leaked into plan JSON")
	}
	var rep prefixExperimentReport
	if err := json.Unmarshal(planRaw, &rep); err != nil || !rep.GraderSelfTestPassed {
		t.Fatalf("expected grader_self_test_passed=true in plan JSON, err=%v rep=%+v", err, rep)
	}
}

func TestExperimentPrefixTextRendersSeparateComponentsByDepth(t *testing.T) {
	rep := prefixExperimentReport{
		Schema: prefixExperimentSchema, Model: "qwen3:8b", GraderSelfTestPassed: true,
		Prefix: eval.PrefixPairSpec{PrefixSHA256: "sha256:abc", PrefixTokens: 4096, EnforcedContextTokens: 16384},
		Families: []pairedPrefixFamilyReport{
			{Family: "tool_args_exact", ShortPass: 1, ShortTotal: 1, PrefixedPass: 0, PrefixedTotal: 1, PrefixedRegression: true},
		},
		ComponentSummary: []experiment.ToolComponentDepthReport{
			{DepthTokens: 0, SelectionPass: 3, SelectionTotal: 3, ExactArgsPass: 2, ExactArgsTotal: 2, LookupFaithfulnessPass: 2, LookupFaithfulnessTotal: 2, EvidenceReflectionPass: 3, EvidenceReflectionTotal: 3},
			{DepthTokens: 4096, SelectionPass: 2, SelectionTotal: 3, ExactArgsPass: 1, ExactArgsTotal: 3, LookupFaithfulnessPass: 1, LookupFaithfulnessTotal: 3, EvidenceReflectionPass: 1, EvidenceReflectionTotal: 3},
		},
	}
	out, _, code := captureCommandOutput(t, func() int {
		return finishPrefixReport(rep, "", "plain")
	})
	if code != exitOK || !strings.Contains(out, "components@0") || !strings.Contains(out, "components@4096") ||
		!strings.Contains(out, "selection=2/3") || !strings.Contains(out, "reflection=1/3") {
		t.Fatalf("prefix text missing separate component depths: code=%d out=%s", code, out)
	}
}
