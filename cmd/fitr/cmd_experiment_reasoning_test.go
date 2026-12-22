package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
)

func TestExperimentReasoningOfflinePlanAndSpaceSeparatedFlags(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "reasoning-plan.json")
	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"reasoning",
			"--digest", "sha256:" + strings.Repeat("a", 64),
			"--build-digest", "sha256:" + strings.Repeat("b", 64),
			"--template-digest", "sha256:" + strings.Repeat("c", 64),
			"--reasoning-budget", "1024",
			"--seed", "9",
			"--plan-out", planPath,
			"--display", "json",
		})
	})
	if code != exitOK || stderr != "" {
		t.Fatalf("offline reasoning exit=%d stderr=%s out=%s", code, stderr, out)
	}
	var plan experiment.ReasoningPlan
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Schema != experiment.ReasoningPlanSchema || !plan.ExploratoryOnly ||
		plan.TemplateSupport != experiment.PromptTemplatePresent ||
		plan.DisabledNumPredict != 300 || plan.EnabledNumPredict != 1024 ||
		len(plan.Tasks) != 7 {
		t.Fatalf("unexpected offline reasoning plan: %+v", plan)
	}
}

type reasoningMockServer struct {
	artifactPath    string
	unsupportedTmpl bool
	promptsByTok    map[int]string
	canonsByTok     map[int]string
}

func (s *reasoningMockServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/props":
		s.serveProps(w)
	case "/slots":
		_, _ = w.Write([]byte(`[{"id":0,"is_processing":false}]`))
	case "/apply-template":
		s.serveApplyTemplate(w, r)
	case "/tokenize":
		s.serveTokenize(w, r)
	case "/completion":
		s.serveCompletion(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *reasoningMockServer) serveProps(w http.ResponseWriter) {
	tmpl := "{{ messages[0].content }}"
	if s.unsupportedTmpl {
		tmpl = ""
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"build_info": "b12977-reasoning-test", "model_path": s.artifactPath,
		"system_info": "CPU", "chat_template": tmpl,
		"default_generation_settings": map[string]any{"n_ctx": 8192},
	})
}

func (s *reasoningMockServer) serveApplyTemplate(w http.ResponseWriter, r *http.Request) {
	if s.unsupportedTmpl {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Messages []map[string]string `json:"messages"`
		Kwargs   map[string]any      `json:"chat_template_kwargs"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	mode := "disabled"
	if v, ok := req.Kwargs["enable_thinking"].(bool); ok && v {
		mode = "enabled"
	}
	content := ""
	if len(req.Messages) > 0 {
		content = req.Messages[0]["content"]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"prompt": mode + ":" + content})
}

func (s *reasoningMockServer) serveTokenize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	modeID := 10
	prompt := req.Content
	switch {
	case strings.HasPrefix(req.Content, "enabled:"):
		modeID = 20
		prompt = strings.TrimPrefix(req.Content, "enabled:")
	case strings.HasPrefix(req.Content, "disabled:"):
		prompt = strings.TrimPrefix(req.Content, "disabled:")
	}
	tok := 100
	for id, p := range s.promptsByTok {
		if p == prompt {
			tok = id
			break
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"tokens": []int{modeID, tok}})
}

func (s *reasoningMockServer) serveCompletion(w http.ResponseWriter, r *http.Request) {
	var req map[string]any
	_ = json.NewDecoder(r.Body).Decode(&req)
	rawIDs, _ := req["prompt"].([]any)
	modeID := int(rawIDs[0].(float64))
	taskTok := int(rawIDs[1].(float64))
	canon := s.canonsByTok[taskTok]

	if modeID == 20 {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": "<think>still checking step by step without closing",
			"stop":    true, "stop_type": "limit", "truncated": false,
			"tokens_evaluated": len(rawIDs), "tokens_predicted": 1024,
			"timings": map[string]any{"prompt_n": len(rawIDs), "predicted_n": 1024, "predicted_ms": 2000.0, "cache_n": 0},
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"content": canon, "stop": true, "stop_type": "eos", "truncated": false,
		"tokens_evaluated": len(rawIDs), "tokens_predicted": 24,
		"timings": map[string]any{"prompt_n": len(rawIDs), "predicted_n": 24, "predicted_ms": 500.0, "cache_n": 0},
	})
}

func newReasoningLiveServer(t *testing.T, artifactPath string, unsupported bool, seed uint64) *httptest.Server {
	t.Helper()
	spec, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := buildReasoningTasks(spec, seed, 1)
	if err != nil {
		t.Fatal(err)
	}
	prompts := make(map[int]string, len(tasks))
	canons := make(map[int]string, len(tasks))
	for i, task := range tasks {
		prompts[100+i] = task.inst.Prompt
		canons[100+i] = task.inst.Canon
	}
	return httptest.NewServer(&reasoningMockServer{
		artifactPath:    artifactPath,
		unsupportedTmpl: unsupported,
		promptsByTok:    prompts,
		canonsByTok:     canons,
	})
}

func TestExperimentReasoningLiveCapturesStarvationAndReplays(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_REASONING_TEST"), 0o600); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(dir, "plan.json")
	outPath := filepath.Join(dir, "report.json")
	srv := newReasoningLiveServer(t, artifactPath, false, 7)
	defer srv.Close()

	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"reasoning", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--reasoning-budget", "1024", "--seed", "7",
			"--plan-out", planPath, "--out", outPath, "--display", "json",
		})
	})
	if code != exitOK || stderr != "" {
		t.Fatalf("live reasoning exit=%d stderr=%s out=%s", code, stderr, out)
	}
	var report experiment.ReasoningReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != experiment.ReasoningStatusCompleted || report.Paired == nil ||
		report.Disabled.Passed != 7 || report.Enabled.Passed != 0 ||
		report.Enabled.UnclosedTraces != 7 || report.Paired.StarvationFlippedToFail != 7 ||
		!report.Paired.McNemarSeparable || report.Paired.TokenDeltaCrossover == nil ||
		report.Paired.TokenDeltaHodgesLehmannDelta == nil || !report.Paired.TokenDeltaPermutationSep {
		t.Fatalf("unexpected reasoning report metrics: %+v", report)
	}
	if err := os.Remove(artifactPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(planPath); err != nil {
		t.Fatal(err)
	}
	verifyReasoningReplayAndTamper(t, outPath, out)
}

func verifyReasoningReplayAndTamper(t *testing.T, outPath, origJSON string) {
	t.Helper()
	noneOut, noneErr, noneCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display=none"})
	})
	if noneCode != exitOK || noneErr != "" || noneOut != "" {
		t.Fatalf("replay none exit=%d stderr=%s out=%s", noneCode, noneErr, noneOut)
	}
	replayPlain, replayErr, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", "--display", "plain", outPath})
	})
	if replayCode != exitOK || replayErr != "" ||
		!strings.Contains(replayPlain, "thinking_disabled passed=7/7") ||
		!strings.Contains(replayPlain, "unclosed=7") ||
		!strings.Contains(replayPlain, "starvation_flipped=7") {
		t.Fatalf("replay plain exit=%d stderr=%s out=%s", replayCode, replayErr, replayPlain)
	}
	replayJSON, replayErr, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "json"})
	})
	if replayCode != exitOK || replayErr != "" || replayJSON != origJSON {
		t.Fatalf("replay json exit=%d stderr=%s", replayCode, replayErr)
	}
	for _, mutated := range []string{
		strings.Replace(origJSON, `"starvation_flipped_to_fail":7`, `"starvation_flipped_to_fail":0`, 1),
		strings.Replace(origJSON, `"unclosed_thinking_trace"`, `"thinking_budget_starvation"`, 1),
	} {
		if err := os.WriteFile(outPath, []byte(mutated), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, badCode := captureCommandOutput(t, func() int {
			return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "none"})
		})
		if badCode != exitError {
			t.Fatalf("tampered reasoning report replay exit=%d, want %d", badCode, exitError)
		}
	}
}

func TestExperimentReasoningLiveUnsupportedTemplateFailsClosed(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_NO_TMPL"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "unsupported.json")
	srv := newReasoningLiveServer(t, artifactPath, true, 7)
	defer srv.Close()

	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"reasoning", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--out", outPath, "--display", "json",
		})
	})
	if code != exitUnresolved || stderr != "" {
		t.Fatalf("unsupported reasoning exit=%d (want %d) stderr=%s out=%s", code, exitUnresolved, stderr, out)
	}
	var report experiment.ReasoningReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != experiment.ReasoningStatusUnsupported || len(report.Observations) != 0 {
		t.Fatalf("expected capability_unsupported with 0 observations, got %+v", report)
	}
	replayOut, _, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "json"})
	})
	if replayCode != exitUnresolved || replayOut != out {
		t.Fatalf("unsupported replay exit=%d, want %d", replayCode, exitUnresolved)
	}
}

func TestExperimentDecodingAndReasoningFlagHelp(t *testing.T) {
	cases := []struct {
		sub  string
		want string
	}{
		{"decoding", "usage: fitr experiment decoding --live --endpoint URL --artifact PATH [-k 1] --out FILE"},
		{"reasoning", "usage: fitr experiment reasoning --live --endpoint URL --artifact PATH [--reasoning-budget 1024] --out FILE"},
	}
	for _, tc := range cases {
		out, stderr, code := captureCommandOutput(t, func() int {
			return cmdExperiment(t.Context(), []string{tc.sub, "--help"})
		})
		norm := strings.Join(strings.Fields(out), " ")
		if code != exitOK || stderr != "" || !strings.Contains(norm, tc.want) {
			t.Fatalf("%s --help exit=%d stderr=%s want=%q out=%s", tc.sub, code, stderr, tc.want, out)
		}
	}
}
