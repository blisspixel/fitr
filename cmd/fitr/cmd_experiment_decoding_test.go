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
	"github.com/blisspixel/fitr/internal/llamaserver"
)

func TestDecodingTaskSchemaAndSyntaxSupersetOfSemanticPass(t *testing.T) {
	spec, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	for seed := range uint64(25) {
		tasks, err := buildDecodingTasks(spec, seed, 1)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(tasks) != 6 {
			t.Fatalf("seed %d: got %d decoding tasks, want 6", seed, len(tasks))
		}
		for _, task := range tasks {
			if !validateDecodingSyntax(task.inst.Canon, task.schema) {
				t.Errorf("%s seed %d: syntax validator rejected canonical JSON", task.plan.TaskID, seed)
			}
			fenced := "```json\n" + task.inst.Canon + "\n```"
			if !validateDecodingSyntax(fenced, task.schema) {
				t.Errorf("%s seed %d: syntax validator rejected fenced canonical JSON", task.plan.TaskID, seed)
			}
			if ok, _ := task.inst.Grade(task.inst.Canon); !ok {
				t.Errorf("%s seed %d: semantic grader rejected canonical JSON", task.plan.TaskID, seed)
			}
			mutated := mutateOneSchemaFieldWrongValue(t, task.inst.Canon)
			if !validateDecodingSyntax(mutated, task.schema) {
				t.Errorf("%s seed %d: schema-valid mutated JSON failed syntax check: %s", task.plan.TaskID, seed, mutated)
			}
			if ok, _ := task.inst.Grade(mutated); ok {
				t.Errorf("%s seed %d: semantic grader accepted mutated JSON: %s", task.plan.TaskID, seed, mutated)
			}
			if validateDecodingSyntax("Here is JSON:\n"+task.inst.Canon, task.schema) {
				t.Errorf("%s seed %d: accepted prose-wrapped JSON", task.plan.TaskID, seed)
			}
		}
	}
}

func mutateOneSchemaFieldWrongValue(t *testing.T, canon string) string {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal([]byte(canon), &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"city", "date", "title", "id", "priority"} {
		switch v := obj[key].(type) {
		case string:
			obj[key] = v + "_wrong"
			raw, _ := json.Marshal(obj)
			return string(raw)
		case float64:
			obj[key] = v + 1
			raw, _ := json.Marshal(obj)
			return string(raw)
		}
	}
	for _, k := range sortedMockKeysForAny(obj) {
		switch tv := obj[k].(type) {
		case float64:
			obj[k] = tv + 1
		case string:
			obj[k] = tv + "_wrong"
		case bool:
			obj[k] = !tv
		default:
			continue
		}
		raw, _ := json.Marshal(obj)
		return string(raw)
	}
	raw, _ := json.Marshal(obj)
	return string(raw)
}

func sortedMockKeysForAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestExperimentDecodingOfflinePlanAndSpaceSeparatedFlags(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "decoding-plan.json")
	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"decoding",
			"--digest", "sha256:" + strings.Repeat("a", 64),
			"--build-digest", "sha256:" + strings.Repeat("b", 64),
			"--grammar-support", "unsupported",
			"--seed", "9",
			"--plan-out", planPath,
			"--display", "json",
		})
	})
	if code != exitOK || stderr != "" {
		t.Fatalf("offline decoding exit=%d stderr=%s out=%s", code, stderr, out)
	}
	var plan experiment.DecodingPlan
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Schema != experiment.DecodingPlanSchema || !plan.ExploratoryOnly ||
		plan.GrammarSupport != experiment.GrammarSupportUnsupported || len(plan.Tasks) != 6 {
		t.Fatalf("unexpected offline decoding plan: %+v", plan)
	}
}

type decodingMockServer struct {
	artifactPath string
	unsupported  bool
	unclosedTurn int
	canonsByPfx  map[string]string
}

func newDecodingMockServer(t *testing.T, s *decodingMockServer) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"build_info": "b12977-decoding-test", "model_path": s.artifactPath,
				"system_info": "CPU", "default_generation_settings": map[string]any{"n_ctx": 8192},
			})
		case "/slots":
			_, _ = w.Write([]byte(`[{"id":0,"is_processing":false}]`))
		case "/tokenize":
			var req struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			id := 100
			for idx, key := range sortedMockKeys(s.canonsByPfx) {
				if req.Content == key {
					id = 100 + idx
					break
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tokens": []int{id, id + 1000}})
		case "/completion":
			s.serveCompletion(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
}

func sortedMockKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func (s *decodingMockServer) serveCompletion(w http.ResponseWriter, r *http.Request) {
	var req map[string]any
	_ = json.NewDecoder(r.Body).Decode(&req)
	_, hasSchema := req["json_schema"]
	if s.unsupported && hasSchema {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"json_schema unsupported"}`))
		return
	}
	if _, isStr := req["prompt"].(string); isStr {
		_, _ = w.Write([]byte(`{"content":"}","stop":true,"stop_type":"limit","truncated":false,"tokens_evaluated":1,"tokens_predicted":1,"timings":{"prompt_n":1,"predicted_n":1,"predicted_ms":5.0}}`))
		return
	}
	rawIDs, _ := req["prompt"].([]any)
	firstTok := int(rawIDs[0].(float64))
	keys := sortedMockKeys(s.canonsByPfx)
	promptKey := keys[firstTok-100]
	canon := s.canonsByPfx[promptKey]

	stopType, truncated, content, predMS := "eos", false, "Here is the JSON:\n"+canon, 40.0
	if s.unclosedTurn > 0 && !hasSchema && firstTok%2 == 0 {
		content, stopType, truncated = "<think>running out of budget...", "limit", true
	}
	if hasSchema {
		predMS = 80.0
		content = canon
		if firstTok%2 == 1 {
			var obj map[string]any
			_ = json.Unmarshal([]byte(canon), &obj)
			for k, v := range obj {
				if sv, ok := v.(string); ok {
					obj[k] = sv + "_wrong"
					break
				}
			}
			b, _ := json.Marshal(obj)
			content = string(b)
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"content": content, "stop": true, "stop_type": stopType, "truncated": truncated,
		"tokens_evaluated": len(rawIDs), "tokens_predicted": 40,
		"timings": map[string]any{"prompt_n": len(rawIDs), "predicted_n": 40, "predicted_ms": predMS, "cache_n": 0},
	})
}

func decodingPromptMap(t *testing.T, seed uint64) map[string]string {
	t.Helper()
	spec, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := buildDecodingTasks(spec, seed, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[string]string, len(tasks))
	for _, task := range tasks {
		m[task.prompt] = task.inst.Canon
	}
	return m
}

func TestExperimentDecodingLiveSeparatesSyntaxFromSemanticsAndReplays(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_DECODING_TEST"), 0o600); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(dir, "plan.json")
	outPath := filepath.Join(dir, "report.json")
	srv := newDecodingMockServer(t, &decodingMockServer{
		artifactPath: artifactPath,
		unclosedTurn: 1,
		canonsByPfx:  decodingPromptMap(t, 7),
	})
	defer srv.Close()

	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"decoding", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--seed", "7", "--plan-out", planPath, "--out", outPath, "--display", "json",
		})
	})
	if code != exitOK || stderr != "" {
		t.Fatalf("live decoding exit=%d stderr=%s out=%s", code, stderr, out)
	}
	var report experiment.DecodingReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != experiment.DecodingStatusCompleted || report.Paired == nil ||
		report.Unconstrained.SyntaxValid != 0 || report.Constrained.SyntaxValid != 6 ||
		report.Paired.SyntaxRepairedButSemanticallyWrong == 0 || report.Paired.DecodeCrossover == nil {
		t.Fatalf("unexpected decoding report metrics: %+v", report)
	}
	foundUnclosed := false
	for _, obs := range report.Observations {
		if obs.Condition == experiment.DecodingConditionUnconstrained && obs.ReasoningDisposition == eval.ReasoningUnclosedTrace {
			foundUnclosed = true
		}
	}
	if !foundUnclosed {
		t.Fatalf("expected unclosed_thinking_trace capture in %+v", report.Observations)
	}

	if err := os.Remove(artifactPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(planPath); err != nil {
		t.Fatal(err)
	}
	verifyDecodingReplayAndTamper(t, outPath, out)
}

func verifyDecodingReplayAndTamper(t *testing.T, outPath, origJSON string) {
	t.Helper()
	replayJSON, replayErr, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "json"})
	})
	if replayCode != exitOK || replayErr != "" || replayJSON != origJSON {
		t.Fatalf("replay json exit=%d stderr=%s", replayCode, replayErr)
	}
	replayPlain, replayErr, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", "--display=plain", outPath})
	})
	if replayCode != exitOK || replayErr != "" || !strings.Contains(replayPlain, "repaired_but_wrong") {
		t.Fatalf("replay plain exit=%d stderr=%s out=%s", replayCode, replayErr, replayPlain)
	}

	tampered := strings.Replace(origJSON, `"syntax_repaired_but_semantically_wrong":`, `"semantic_tamper_invalid":`, 1)
	if err := os.WriteFile(outPath, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, badCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "none"})
	})
	if badCode != exitError {
		t.Fatalf("tampered decoding report replay exit=%d, want %d", badCode, exitError)
	}
}

func TestExperimentDecodingLiveUnsupportedGrammarFailsClosedAndReplays(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(artifactPath, []byte("GGUF_UNSUPPORTED"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "unsupported-report.json")
	srv := newDecodingMockServer(t, &decodingMockServer{
		artifactPath: artifactPath,
		unsupported:  true,
		canonsByPfx:  decodingPromptMap(t, 7),
	})
	defer srv.Close()

	out, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{
			"decoding", "--live", "--endpoint", srv.URL, "--artifact", artifactPath,
			"--out", outPath, "--display", "json",
		})
	})
	if code != exitUnresolved || stderr != "" {
		t.Fatalf("unsupported decoding exit=%d (want %d) stderr=%s out=%s", code, exitUnresolved, stderr, out)
	}
	var report experiment.DecodingReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != experiment.DecodingStatusUnsupported || len(report.Observations) != 0 {
		t.Fatalf("expected capability_unsupported with 0 observations, got %+v", report)
	}
	replayOut, _, replayCode := captureCommandOutput(t, func() int {
		return cmdExperiment(context.Background(), []string{"replay", outPath, "--display", "json"})
	})
	if replayCode != exitUnresolved || replayOut != out {
		t.Fatalf("unsupported replay exit=%d, want %d", replayCode, exitUnresolved)
	}
}

func TestGradeDecodingCellTreatsLimitStopAsTruncated(t *testing.T) {
	spec, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := buildDecodingTasks(spec, 7, 1)
	if err != nil || len(tasks) == 0 {
		t.Fatalf("buildDecodingTasks err=%v len=%d", err, len(tasks))
	}
	task := tasks[0]
	plan := experiment.DecodingPlan{VerifierDigest: "sha256:" + strings.Repeat("a", 64)}
	comp := llamaserver.TokenCompletion{
		Content:        "<think>still reasoning",
		StopType:       "limit",
		Truncated:      false,
		PredictedCount: 300,
		PredictedMS:    1000,
	}
	obs := gradeDecodingCell(plan, task, experiment.DecodingConditionUnconstrained, 1, comp)
	if !obs.Truncated || obs.ReasoningDisposition != eval.ReasoningUnclosedTrace {
		t.Fatalf("stop_type=limit with Truncated=false got Truncated=%v Disposition=%q, want truncated unclosed_thinking_trace",
			obs.Truncated, obs.ReasoningDisposition)
	}
}
