package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/ollama"
)

func writeFixtureMCPCatalogFile(t *testing.T, dir, filename string, count int, prefix string, withComplex bool) string {
	t.Helper()
	tools := make([]map[string]any, 0, count)
	for i := range count {
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string"},
			},
			"required": []string{"query"},
		}
		if withComplex && i == 0 {
			schema["oneOf"] = []any{
				map[string]any{"required": []string{"query"}},
				map[string]any{"properties": map[string]any{"id": map[string]any{"type": "string"}}},
			}
		}
		tools = append(tools, map[string]any{
			"name":        fmt.Sprintf("%s_tool_%02d", prefix, i),
			"description": fmt.Sprintf("Secret private tool %s %02d", prefix, i),
			"inputSchema": schema,
		})
	}
	raw, err := json.Marshal(map[string]any{"tools": tools})
	if err != nil {
		t.Fatalf("marshal catalog: %v", err)
	}
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	return path
}

type mockToolCatalogServer struct {
	mu            sync.Mutex
	mode          string // "pass", "context_limit", "wrong_name", "schema_incompat"
	catalogTools  []ollama.Tool
	canonByPrompt map[string]json.RawMessage
	seenTruncate  int
	seenShift     int
	seenToolLens  []int
	seenNumCtx    []int
	server        *httptest.Server
}

func startMockToolCatalogOllama(t *testing.T, mode string, catalogTools []ollama.Tool) *mockToolCatalogServer {
	t.Helper()
	canonByPrompt := make(map[string]json.RawMessage)
	for seed := uint64(7); seed <= 14; seed++ {
		inst := eval.BuildBaselineFanoutInstance(seed)
		if _, args, ok := strings.Cut(inst.Canon, " "); ok {
			canonByPrompt[inst.Prompt] = json.RawMessage(args)
		}
	}
	m := &mockToolCatalogServer{mode: mode, catalogTools: catalogTools, canonByPrompt: canonByPrompt}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5:14b","digest":"sha256:aaa"},{"name":"gemma4:e2b","digest":"sha256:bbb"},{"name":"qwen3:8b","digest":"sha256:ccc"}]}`))
		case "/api/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"0.40.4"}`))
		case "/api/chat":
			m.handleChat(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockToolCatalogServer) handleChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model    string           `json:"model"`
		Messages []ollama.Message `json:"messages"`
		Tools    []ollama.Tool    `json:"tools"`
		Truncate *bool            `json:"truncate"`
		Shift    *bool            `json:"shift"`
		Options  struct {
			NumCtx int `json:"num_ctx"`
		} `json:"options"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		return
	}
	m.recordChat(req.Truncate, req.Shift, len(req.Tools), req.Options.NumCtx)

	isCatalog := len(req.Tools) > 12
	if isCatalog && m.writeErrorMode(w) {
		return
	}
	prompt := ""
	if len(req.Messages) > 0 {
		prompt = req.Messages[0].Content
	}
	promptTokens := 1450
	if isCatalog {
		promptTokens = 21466
	}
	resp := map[string]any{
		"message":           m.buildReplyMessage(prompt, isCatalog),
		"done":              true,
		"done_reason":       "stop",
		"eval_count":        32,
		"eval_duration":     100_000_000,
		"prompt_eval_count": promptTokens,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (m *mockToolCatalogServer) recordChat(truncate, shift *bool, toolLen, numCtx int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if truncate != nil && !*truncate {
		m.seenTruncate++
	}
	if shift != nil && !*shift {
		m.seenShift++
	}
	m.seenToolLens = append(m.seenToolLens, toolLen)
	m.seenNumCtx = append(m.seenNumCtx, numCtx)
}

func (m *mockToolCatalogServer) writeErrorMode(w http.ResponseWriter) bool {
	switch m.mode {
	case "context_limit":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"{\"error\":{\"type\":\"exceed_context_size_error\",\"n_prompt_tokens\":21466,\"n_ctx\":8192}}"}`))
		return true
	case "schema_incompat":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"unsupported JSON schema keyword oneOf in grammar"}`))
		return true
	default:
		return false
	}
}

func (m *mockToolCatalogServer) buildReplyMessage(prompt string, isCatalog bool) ollama.Message {
	msg := ollama.Message{Role: "assistant"}
	args, wantsCall := m.canonByPrompt[prompt]
	if !wantsCall {
		msg.Content = "A hash table maps keys to values in expected constant time."
		return msg
	}
	call := ollama.ToolCall{}
	if isCatalog && m.mode == "wrong_name" {
		call.Function.Name = m.catalogTools[0].Function.Name
		call.Function.Arguments = json.RawMessage(`{"query":"wrong"}`)
	} else {
		call.Function.Name = eval.CatalogTargetToolName
		call.Function.Arguments = args
	}
	msg.ToolCalls = []ollama.ToolCall{call}
	return msg
}

func TestCmdExperimentToolCatalogPassAndReplay(t *testing.T) {
	dir := t.TempDir()
	catPath := writeFixtureMCPCatalogFile(t, dir, "numinous.json", 44, "numinous_private", true)
	parsed, err := experiment.LoadToolCatalog(catPath)
	if err != nil {
		t.Fatalf("LoadToolCatalog: %v", err)
	}
	mock := startMockToolCatalogOllama(t, "pass", parsed.Tools)
	t.Setenv("OLLAMA_BASE_URL", mock.server.URL)

	outPath := filepath.Join(dir, "tool-catalog-report.json")
	code := cmdExperiment(context.Background(), []string{
		"tool-catalog", "qwen2.5:14b",
		"--catalog", catPath,
		"--ctx", "32768",
		"-k", "2",
		"--out", outPath,
		"--display", "none",
	})
	if code != exitOK {
		t.Fatalf("cmdExperiment tool-catalog exit = %d, want %d", code, exitOK)
	}

	// Verify truncate:false, shift:false, num_ctx=32768, and 12 / 45 / 44 tool counts.
	if mock.seenTruncate != 6 || mock.seenShift != 6 {
		t.Fatalf("truncate:false=%d shift:false=%d, want 6 each", mock.seenTruncate, mock.seenShift)
	}
	wantLens := []int{12, 12, 45, 45, 44, 44}
	if len(mock.seenToolLens) != len(wantLens) {
		t.Fatalf("seen tool counts = %v, want %v", mock.seenToolLens, wantLens)
	}
	for i, want := range wantLens {
		if mock.seenToolLens[i] != want || mock.seenNumCtx[i] != 32768 {
			t.Fatalf("call %d: tools=%d ctx=%d, want tools=%d ctx=32768", i, mock.seenToolLens[i], mock.seenNumCtx[i], want)
		}
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if strings.Contains(string(raw), "numinous_private") || strings.Contains(string(raw), "Secret private tool") {
		t.Fatalf("saved report leaked private catalog names/descriptions")
	}

	// Both `fitr experiment replay` and `fitr experiment tool-catalog <report>` must succeed.
	if rc := cmdExperimentReplay([]string{"--display", "none", outPath}); rc != exitOK {
		t.Fatalf("cmdExperimentReplay exit = %d, want %d", rc, exitOK)
	}
	if rc := cmdExperiment(context.Background(), []string{"tool-catalog", "--display", "none", outPath}); rc != exitOK {
		t.Fatalf("reopen tool-catalog report exit = %d, want %d", rc, exitOK)
	}

	// Tampered report must fail replay.
	tamperedPath := filepath.Join(dir, "tampered.json")
	tampered := strings.Replace(string(raw), `"status": "pass"`, `"status": "degraded"`, 1)
	if err := os.WriteFile(tamperedPath, []byte(tampered), 0o600); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	if rc := cmdExperimentReplay([]string{"--display", "none", tamperedPath}); rc != exitError {
		t.Fatalf("tampered replay exit = %d, want %d", rc, exitError)
	}
}

func TestCmdExperimentToolCatalogContextLimitAtSmallCtx(t *testing.T) {
	dir := t.TempDir()
	catPath := writeFixtureMCPCatalogFile(t, dir, "numinous.json", 44, "numinous_private", true)
	parsed, err := experiment.LoadToolCatalog(catPath)
	if err != nil {
		t.Fatalf("LoadToolCatalog: %v", err)
	}
	mock := startMockToolCatalogOllama(t, "context_limit", parsed.Tools)
	t.Setenv("OLLAMA_BASE_URL", mock.server.URL)

	outPath := filepath.Join(dir, "ctx-limit.json")
	code := cmdExperiment(context.Background(), []string{
		"tool-catalog", "gemma4:e2b",
		"--catalog", catPath,
		"--ctx", "8192",
		"-k", "2",
		"--out", outPath,
		"--display", "none",
	})
	if code != exitUnresolved {
		t.Fatalf("context_limit exit = %d, want %d", code, exitUnresolved)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	rep, err := experiment.ReplayToolCatalogReport(raw)
	if err != nil {
		t.Fatalf("ReplayToolCatalogReport: %v", err)
	}
	if rep.Status != experiment.ToolCatalogStatusContextLimit {
		t.Fatalf("status = %q, want context_limit", rep.Status)
	}
	if rep.ContextAdvice.FitsDeclaredContext == nil || *rep.ContextAdvice.FitsDeclaredContext {
		t.Fatalf("expected fits_declared_context=false, got %+v", rep.ContextAdvice)
	}
	if !strings.Contains(rep.ContextAdvice.Advice, "at least 21978 tokens") {
		t.Fatalf("advice missing measured minimum context: %q", rep.ContextAdvice.Advice)
	}
}

func TestCmdExperimentToolCatalogWrongSelectionAndSchemaIncompat(t *testing.T) {
	dir := t.TempDir()
	// Second, unrelated 16-tool catalog runs with zero code changes.
	catPath := writeFixtureMCPCatalogFile(t, dir, "ops.json", 16, "ops_private", true)
	parsed, err := experiment.LoadToolCatalog(catPath)
	if err != nil {
		t.Fatalf("LoadToolCatalog: %v", err)
	}

	wrongMock := startMockToolCatalogOllama(t, "wrong_name", parsed.Tools)
	t.Setenv("OLLAMA_BASE_URL", wrongMock.server.URL)
	wrongOut := filepath.Join(dir, "wrong.json")
	if code := cmdExperiment(context.Background(), []string{
		"tool-catalog", "qwen3:8b", "--catalog", catPath, "--ctx", "32768", "-k", "2", "--out", wrongOut, "--display", "none",
	}); code != exitGates {
		t.Fatalf("wrong_name exit = %d, want %d", code, exitGates)
	}
	rawWrong, err := os.ReadFile(wrongOut)
	if err != nil {
		t.Fatalf("read wrong report: %v", err)
	}
	if strings.Contains(string(rawWrong), "ops_private") {
		t.Fatal("wrong_name report leaked private catalog tool name")
	}
	repWrong, err := experiment.ReplayToolCatalogReport(rawWrong)
	if err != nil {
		t.Fatalf("replay wrong report: %v", err)
	}
	if repWrong.Status != experiment.ToolCatalogStatusDegraded {
		t.Fatalf("status = %q, want degraded", repWrong.Status)
	}

	schemaMock := startMockToolCatalogOllama(t, "schema_incompat", parsed.Tools)
	t.Setenv("OLLAMA_BASE_URL", schemaMock.server.URL)
	schemaOut := filepath.Join(dir, "schema.json")
	if code := cmdExperiment(context.Background(), []string{
		"tool-catalog", "qwen3:8b", "--catalog", catPath, "--ctx", "32768", "-k", "1", "--out", schemaOut, "--display", "none",
	}); code != exitUnresolved {
		t.Fatalf("schema_incompat exit = %d, want %d", code, exitUnresolved)
	}
	rawSchema, err := os.ReadFile(schemaOut)
	if err != nil {
		t.Fatalf("read schema report: %v", err)
	}
	repSchema, err := experiment.ReplayToolCatalogReport(rawSchema)
	if err != nil {
		t.Fatalf("replay schema report: %v", err)
	}
	if repSchema.Status != experiment.ToolCatalogStatusSchemaIncompat {
		t.Fatalf("status = %q, want schema_incompatible", repSchema.Status)
	}
}

func TestCmdExperimentToolCatalogPlanOnlyAndValidation(t *testing.T) {
	dir := t.TempDir()
	catPath := writeFixtureMCPCatalogFile(t, dir, "catalog.json", 12, "alpha", false)
	outPath := filepath.Join(dir, "plan.json")

	// Space-separated flags must survive permute.
	permuted := permute([]string{"qwen3:8b", "--catalog", catPath, "--ctx", "16384", "--output-reserve", "512", "--plan-only", "--out", outPath, "--display", "none"})
	code := cmdExperiment(context.Background(), append([]string{"tool-catalog"}, permuted...))
	if code != exitOK {
		t.Fatalf("plan-only exit = %d, want %d", code, exitOK)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read plan-only report: %v", err)
	}
	rep, err := experiment.ReplayToolCatalogReport(raw)
	if err != nil {
		t.Fatalf("replay plan-only report: %v", err)
	}
	if rep.Status != experiment.ToolCatalogStatusPlanned || len(rep.Trials) != 0 {
		t.Fatalf("unexpected plan-only report: status=%q trials=%d", rep.Status, len(rep.Trials))
	}

	// Truncated catalog (non-empty nextCursor) must be refused before any network call.
	truncPath := filepath.Join(dir, "truncated.json")
	if err := os.WriteFile(truncPath, []byte(`{"tools":[{"name":"a","inputSchema":{"type":"object"}}],"nextCursor":"more"}`), 0o600); err != nil {
		t.Fatalf("write truncated: %v", err)
	}
	if rc := cmdExperiment(context.Background(), []string{
		"tool-catalog", "qwen3:8b", "--catalog", truncPath, "--ctx", "16384", "--plan-only", "--display", "none",
	}); rc != exitError {
		t.Fatalf("truncated catalog exit = %d, want %d", rc, exitError)
	}

	// Plain and JSON render paths work on saved reports and help works.
	if rc := cmdExperiment(context.Background(), []string{"tool-catalog", "--display", "plain", outPath}); rc != exitOK {
		t.Fatalf("plain display exit = %d, want %d", rc, exitOK)
	}
	if rc := cmdExperiment(context.Background(), []string{"tool-catalog", "--display", "json", outPath}); rc != exitOK {
		t.Fatalf("json display exit = %d, want %d", rc, exitOK)
	}
	if rc := cmdExperiment(context.Background(), []string{"tool-catalog", "--help"}); rc != exitOK {
		t.Fatalf("help exit = %d, want %d", rc, exitOK)
	}
}
