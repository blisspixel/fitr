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

	"github.com/blisspixel/fitr/internal/experiment"
)

func TestExperimentPromptRenderOfflinePlanAndReplay(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "plan.json")
	out, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"prompt-render",
			"--digest", "sha256:" + strings.Repeat("a", 64),
			"--build-digest", "sha256:" + strings.Repeat("b", 64),
			"--template-digest", "sha256:" + strings.Repeat("c", 64),
			"--thinking", "disabled",
			"--seed", "9",
			"--plan-out", planPath,
			"--display", "json",
		})
	})
	if code != exitOK {
		t.Fatalf("offline prompt-render exit=%d out=%s", code, out)
	}
	var plan experiment.PromptRenderPlan
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Schema != experiment.PromptRenderPlanSchema || !plan.ExploratoryOnly || plan.TemplateSupport != experiment.PromptTemplatePresent || len(plan.Tasks) != 2 {
		t.Fatalf("unexpected offline plan: %+v", plan)
	}
}

func newPromptRenderTestServer(t *testing.T, artifactPath, chatTemplate string, applyCalls, parseSpecialTrue *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"build_info":                  "b12977-test",
				"model_path":                  artifactPath,
				"system_info":                 "CPU",
				"chat_template":               chatTemplate,
				"default_generation_settings": map[string]any{"n_ctx": 8192},
			})
		case "/slots":
			_, _ = w.Write([]byte(`[{"id":0,"is_processing":false}]`))
		case "/apply-template":
			if applyCalls != nil {
				*applyCalls++
			}
			if chatTemplate == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"prompt":"<|im_start|>user\nhi<|im_end|>\n<|im_start|>assistant\n"}`))
		case "/tokenize":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if v, ok := req["parse_special"].(bool); ok && v {
				if parseSpecialTrue != nil {
					*parseSpecialTrue++
				}
				_, _ = w.Write([]byte(`{"tokens":[10,11,12,13,14,15]}`))
				return
			}
			_, _ = w.Write([]byte(`{"tokens":[1,2,3,4,5]}`))
		case "/completion":
			var req struct {
				Prompt []int `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			stopType, content := "limit", "def parse_duration(s):\n    return 0\n"
			if chatTemplate != "" {
				stopType, content = "eos", "```python discounts.py\ndef percent_off(a, p):\n    return a - (a * p / 100)\n```"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"content": content, "stop": true, "stop_type": stopType, "truncated": false,
				"tokens_evaluated": len(req.Prompt), "tokens_predicted": 40,
				"timings": map[string]any{"prompt_n": len(req.Prompt), "prompt_ms": 10.0, "predicted_n": 40, "predicted_ms": 80.0, "cache_n": 0},
			})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestExperimentPromptRenderLiveMissingTemplateAndReplay(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_TEST_BYTES"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "report.json")
	planPath := filepath.Join(dir, "plan.json")
	srv := newPromptRenderTestServer(t, artifactPath, "", nil, nil)
	defer srv.Close()

	stdout, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"prompt-render", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--thinking", "disabled", "--seed", "4", "--plan-out", planPath, "--out", outPath, "--display", "json",
		})
	})
	if code != exitOK {
		t.Fatalf("live prompt-render exit=%d out=%s", code, stdout)
	}
	var report experiment.PromptRenderReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	if report.Plan.TemplateSupport != experiment.PromptTemplateMissing || report.Plain.OutputLimitExhausted != 2 || report.ChatTemplate.Unavailable != 2 {
		t.Fatalf("unexpected live report: %+v", report)
	}
	replayOut, replayCode := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "json"})
	})
	if replayCode != exitOK {
		t.Fatalf("replay exit=%d out=%s", replayCode, replayOut)
	}
	var replayed experiment.PromptRenderReport
	if err := json.Unmarshal([]byte(replayOut), &replayed); err != nil || replayed.Plan.PlanSHA256 != report.Plan.PlanSHA256 {
		t.Fatalf("replayed report mismatch: %+v, %v", replayed, err)
	}
	report.ChatTemplate.Unavailable = 0
	tampered, _ := json.Marshal(report)
	if err := os.WriteFile(outPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	_, badCode := captureTopStderr(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath})
	})
	if badCode != exitError {
		t.Fatalf("tampered replay exit=%d, want %d", badCode, exitError)
	}
}

func TestExperimentPromptRenderLiveWithChatTemplateAndPlainDisplay(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_TEST_TEMPLATE_BYTES"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "report-chat.json")
	var applyCalls, parseSpecialTrue int
	srv := newPromptRenderTestServer(t, artifactPath, "{{ messages[0].content }}", &applyCalls, &parseSpecialTrue)
	defer srv.Close()

	stdout, code := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"prompt-render", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--thinking", "disabled", "--num-predict", "700", "--out", outPath, "--display", "plain",
		})
	})
	if code != exitOK {
		t.Fatalf("live prompt-render with template exit=%d out=%s", code, stdout)
	}
	if applyCalls != 2 || parseSpecialTrue != 2 {
		t.Fatalf("applyCalls=%d parseSpecialTrue=%d, want 2/2", applyCalls, parseSpecialTrue)
	}
	for _, want := range []string{"Prompt rendering comparison (exploratory)", "template   present", "thinking   disabled"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("plain output missing %q:\n%s", want, stdout)
		}
	}
	replayOut, replayCode := captureTopStdout(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "plain"})
	})
	if replayCode != exitOK || !strings.Contains(replayOut, "Prompt rendering comparison") {
		t.Fatalf("plain replay failed: code=%d out=%s", replayCode, replayOut)
	}
}
