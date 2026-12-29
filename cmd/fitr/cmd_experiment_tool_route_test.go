package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
	"github.com/blisspixel/fitr/internal/ollama"
)

type mockToolRouteAnswer struct {
	isCall bool
	name   string
	args   string
	text   string
}

type mockToolRouteServer struct {
	mu                sync.Mutex
	mode              string // "agree", "diverge_prose", "fault_dropped_frame", "noisy_aa", "unsupported_v1"
	answersByPrompt   map[string]mockToolRouteAnswer
	nativeChatCalls   int
	nativeStreamCalls int
	oaiNonStreamCalls int
	oaiStreamCalls    int
	seenReasoningNone bool
	seenToolChoice    string
	seenExtensions    int
	aaCountByPrompt   map[string]int
	server            *httptest.Server
}

func buildMockToolRouteAnswers(t *testing.T, seed uint64, k, aaPairs int, catalogTools []ollama.Tool) map[string]mockToolRouteAnswer {
	t.Helper()
	opts := toolRouteOptions{
		seed:            seed,
		instancesPerFam: k,
		aaPairs:         aaPairs,
	}
	var cat *experiment.ParsedToolCatalog
	if len(catalogTools) > 0 {
		cat = &experiment.ParsedToolCatalog{
			Summary: experiment.ToolCatalogSummary{
				CatalogSHA256: experiment.OutputDigest("mock-catalog"),
				ToolCount:     len(catalogTools),
				SchemaBytes:   128,
				RawBytes:      256,
			},
			Tools: catalogTools,
		}
	}
	_, prepared, _, _, err := buildToolRoutePairs(opts, cat)
	if err != nil {
		t.Fatalf("buildToolRoutePairs: %v", err)
	}
	out := make(map[string]mockToolRouteAnswer, len(prepared))
	for _, item := range prepared {
		if item.plan.Need == "tool_restraint" {
			txt := item.inst.Canon
			if strings.TrimSpace(txt) == "" || txt == "(no tool call)" {
				txt = "Direct plain answer."
			}
			out[item.inst.Prompt] = mockToolRouteAnswer{isCall: false, text: txt}
			continue
		}
		name, args, ok := strings.Cut(item.inst.Canon, " ")
		if !ok {
			t.Fatalf("unexpected canon %q", item.inst.Canon)
		}
		out[item.inst.Prompt] = mockToolRouteAnswer{isCall: true, name: name, args: args}
	}
	return out
}

func startMockToolRouteServer(t *testing.T, backendKind, mode string, answers map[string]mockToolRouteAnswer) *mockToolRouteServer {
	t.Helper()
	m := &mockToolRouteServer{
		mode:            mode,
		answersByPrompt: answers,
		aaCountByPrompt: make(map[string]int),
	}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen3:8b","digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`))
		case "/api/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"0.40.4"}`))
		case "/props":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"build_info":"b12774","model_path":"/models/qwen3.gguf","chat_template_caps":{"supports_tools":true},"default_generation_settings":{"n_ctx":8192}}`))
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"qwen3:8b"}]}`))
		case "/api/chat":
			m.handleOllamaChat(w, r)
		case "/v1/chat/completions":
			m.handleOAIChat(w, r, backendKind)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockToolRouteServer) handleOllamaChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stream   bool             `json:"stream"`
		Messages []ollama.Message `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
		return
	}
	prompt := ""
	if len(req.Messages) > 0 {
		prompt = req.Messages[0].Content
	}
	m.mu.Lock()
	if req.Stream {
		m.nativeStreamCalls++
	} else {
		m.nativeChatCalls++
	}
	seenCount := m.aaCountByPrompt[prompt]
	m.aaCountByPrompt[prompt] = seenCount + 1
	ans := m.answersByPrompt[prompt]
	mode := m.mode
	m.mu.Unlock()

	if req.Stream {
		m.writeOllamaStream(w, ans, mode)
		return
	}
	// Planted noisy A/A control: second identical non-streamed call on the same prompt flips.
	if mode == "noisy_aa" && seenCount == 1 {
		if ans.isCall {
			writeOllamaNonStream(w, ollama.Message{Role: "assistant", Content: "no call"})
		} else {
			var tc ollama.ToolCall
			tc.Function.Name = "spurious_tool"
			tc.Function.Arguments = json.RawMessage(`{}`)
			writeOllamaNonStream(w, ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{tc}})
		}
		return
	}
	writeOllamaNonStream(w, answerToOllamaMessage(ans, false))
}

func (m *mockToolRouteServer) writeOllamaStream(w http.ResponseWriter, ans mockToolRouteAnswer, mode string) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	if mode == "fault_dropped_frame" {
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","tool_calls":[{"index":1,"function":{"name":"bad","arguments":{}}}]},"done":false}` + "\n"))
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop"}` + "\n"))
		return
	}
	if ans.isCall {
		if mode == "diverge_prose" {
			_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"<tool_call>{\"name\":\"` + ans.name + `\",\"arguments\":{}}</tool_call>"},"done":false}` + "\n"))
		} else {
			mid := len(ans.args) / 2
			part1, _ := json.Marshal(ans.args[:mid])
			part2, _ := json.Marshal(ans.args[mid:])
			_, _ = fmt.Fprintf(w, `{"message":{"role":"assistant","content":"","tool_calls":[{"index":0,"function":{"name":%q,"arguments":%s}}]},"done":false}`+"\n", ans.name, part1)
			_, _ = fmt.Fprintf(w, `{"message":{"role":"assistant","content":"","tool_calls":[{"index":0,"function":{"arguments":%s}}]},"done":false}`+"\n", part2)
		}
	} else {
		txt, _ := json.Marshal(ans.text)
		_, _ = fmt.Fprintf(w, `{"message":{"role":"assistant","content":%s},"done":false}`+"\n", txt)
	}
	_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","prompt_eval_count":42,"eval_count":12}` + "\n"))
}

func writeOllamaNonStream(w http.ResponseWriter, msg ollama.Message) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message":           msg,
		"done":              true,
		"done_reason":       "stop",
		"prompt_eval_count": 42,
		"eval_count":        12,
	})
}

func (m *mockToolRouteServer) handleOAIChat(w http.ResponseWriter, r *http.Request, backendKind string) {
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":{"message":"bad json"}}`, http.StatusBadRequest)
		return
	}
	stream, _ := req["stream"].(bool)
	prompt := extractOAIPrompt(req)
	m.mu.Lock()
	mode := m.mode
	if mode == "unsupported_v1" {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if stream {
		m.oaiStreamCalls++
	} else {
		m.oaiNonStreamCalls++
	}
	if req["reasoning_effort"] == "none" {
		m.seenReasoningNone = true
	}
	if tc, ok := req["tool_choice"].(string); ok && tc != "" {
		m.seenToolChoice = tc
	}
	if _, hasTopK := req["top_k"]; hasTopK {
		m.seenExtensions++
	}
	ans := m.answersByPrompt[prompt]
	m.mu.Unlock()

	if !stream {
		writeOAINonStream(w, ans)
		return
	}
	writeOAIStream(w, ans, mode, backendKind)
}

func extractOAIPrompt(req map[string]any) string {
	msgs, _ := req["messages"].([]any)
	if len(msgs) == 0 {
		return ""
	}
	first, _ := msgs[0].(map[string]any)
	s, _ := first["content"].(string)
	return s
}

func writeOAINonStream(w http.ResponseWriter, ans mockToolRouteAnswer) {
	w.Header().Set("Content-Type", "application/json")
	msg := map[string]any{"role": "assistant", "content": ans.text}
	finish := "stop"
	if ans.isCall {
		msg["content"] = ""
		msg["tool_calls"] = []map[string]any{{
			"id":   "call_0",
			"type": "function",
			"function": map[string]any{
				"name":      ans.name,
				"arguments": ans.args,
			},
		}}
		finish = "tool_calls"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []map[string]any{{"message": msg, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": 42, "completion_tokens": 12},
	})
}

func writeOAIStream(w http.ResponseWriter, ans mockToolRouteAnswer, mode, _ string) {
	w.Header().Set("Content-Type", "text/event-stream")
	if mode == "fault_dropped_frame" {
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":1,\"id\":\"c2\",\"type\":\"function\",\"function\":{\"name\":\"f\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":4}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		return
	}
	if ans.isCall {
		writeOAIStreamCall(w, ans, mode == "diverge_prose")
	} else {
		mid := len(ans.text) / 2
		c1, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]any{"role": "assistant", "content": ans.text[:mid]}}}})
		c2, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]any{"content": ans.text[mid:]}, "finish_reason": "stop"}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", c1)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", c2)
	}
	_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":42,\"completion_tokens\":12}}\n\n"))
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
}

func writeOAIStreamCall(w http.ResponseWriter, ans mockToolRouteAnswer, proseMode bool) {
	if proseMode {
		prose := fmt.Sprintf(`<tool_call>{"name":%q,"arguments":%s}</tool_call>`, ans.name, ans.args)
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{
				"delta":         map[string]any{"role": "assistant", "content": prose},
				"finish_reason": "stop",
			}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\n"))
		return
	}
	mid := len(ans.args) / 2
	c1, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{
			"delta": map[string]any{
				"role": "assistant",
				"tool_calls": []map[string]any{{
					"index": 0, "id": "call_0", "type": "function",
					"function": map[string]any{"name": ans.name, "arguments": ans.args[:mid]},
				}},
			},
		}},
	})
	c2, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{
			"delta": map[string]any{
				"tool_calls": []map[string]any{{
					"index":    0,
					"function": map[string]any{"arguments": ans.args[mid:]},
				}},
			},
			"finish_reason": "tool_calls",
		}},
	})
	_, _ = w.Write([]byte("data: " + string(c1) + "\n\n"))
	_, _ = w.Write([]byte("data: " + string(c2) + "\n\n"))
}

func answerToOllamaMessage(ans mockToolRouteAnswer, prose bool) ollama.Message {
	if !ans.isCall {
		return ollama.Message{Role: "assistant", Content: ans.text}
	}
	if prose {
		return ollama.Message{Role: "assistant", Content: fmt.Sprintf(`<tool_call>{"name":%q,"arguments":%s}</tool_call>`, ans.name, ans.args)}
	}
	var tc ollama.ToolCall
	tc.Function.Name = ans.name
	tc.Function.Arguments = json.RawMessage(ans.args)
	return ollama.Message{Role: "assistant", ToolCalls: []ollama.ToolCall{tc}}
}

func TestCmdExperimentToolRouteOfflinePlanAndReplay(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "plan.json")
	repPath := filepath.Join(dir, "planned-report.json")
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--backend", "ollama", "-k", "2", "--aa-pairs", "4",
			"--plan-out", planPath, "--out", repPath, "--display", "json",
		})
	})
	if code != exitOK {
		t.Fatalf("offline plan exit=%d stderr=%s", code, stderr)
	}
	var rep experiment.ToolRouteReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if rep.Status != experiment.ToolRouteStatusPlanned || len(rep.Plan.Pairs) != 28 {
		t.Fatalf("status=%s pairs=%d, want planned/28", rep.Status, len(rep.Plan.Pairs))
	}
	if _, err := os.Stat(planPath); err != nil {
		t.Fatalf("plan file missing: %v", err)
	}
	// Replay via `fitr experiment replay` and `fitr experiment tool-route <report.json>`.
	_, replayErr, replayCode := replayTiming(t, repPath, "--display", "plain")
	if replayCode != exitOK {
		t.Fatalf("replay exit=%d stderr=%s", replayCode, replayErr)
	}
	_, reopenErr, reopenCode := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{"tool-route", repPath, "--display", "plain"})
	})
	if reopenCode != exitOK {
		t.Fatalf("reopen exit=%d stderr=%s", reopenCode, reopenErr)
	}
}

func TestCmdExperimentToolRouteLiveOllamaOAIAndNativeStreamAgree(t *testing.T) {
	answers := buildMockToolRouteAnswers(t, 7, 2, 2, nil)
	mock := startMockToolRouteServer(t, "ollama", "agree", answers)
	dir := t.TempDir()

	t.Run("ollama native nonstream vs v1 SSE stream", func(t *testing.T) {
		outPath := filepath.Join(dir, "oai-stream.json")
		stdout, stderr, code := captureCommandOutput(t, func() int {
			return cmdExperiment(t.Context(), []string{
				"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", mock.server.URL,
				"-k", "2", "--aa-pairs", "2", "--out", outPath, "--display", "json",
			})
		})
		if code != exitOK {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
		var rep experiment.ToolRouteReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if rep.Status != experiment.ToolRouteStatusAgreed || rep.PilotDecision != experiment.ToolRouteDecisionNoGo {
			t.Fatalf("status=%s decision=%s", rep.Status, rep.PilotDecision)
		}
		if rep.Paired.GradedPairs != 24 || rep.Paired.BothPass != 24 {
			t.Fatalf("paired=%+v", rep.Paired)
		}
		if !mock.seenReasoningNone || mock.nativeChatCalls == 0 || mock.oaiStreamCalls == 0 {
			t.Fatalf("mock stats: reasoningNone=%t native=%d oaiStream=%d", mock.seenReasoningNone, mock.nativeChatCalls, mock.oaiStreamCalls)
		}
		// Offline replay verifies exact match and rejects tampering.
		_, rErr, rCode := replayTiming(t, outPath, "--display", "none")
		if rCode != exitOK {
			t.Fatalf("replay failed: code=%d err=%s", rCode, rErr)
		}
	})

	t.Run("ollama native nonstream vs native NDJSON stream", func(t *testing.T) {
		outPath := filepath.Join(dir, "native-stream.json")
		stdout, stderr, code := captureCommandOutput(t, func() int {
			return cmdExperiment(t.Context(), []string{
				"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", mock.server.URL,
				"--arm-b", "native-stream", "-k", "1", "--aa-pairs", "0", "--out", outPath, "--display", "json",
			})
		})
		if code != exitOK {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
		var rep experiment.ToolRouteReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if rep.Status != experiment.ToolRouteStatusAgreed || rep.Plan.ArmB.Path != "/api/chat" || !rep.Plan.ArmB.Stream {
			t.Fatalf("rep=%+v", rep)
		}
		if mock.nativeStreamCalls != 12 {
			t.Fatalf("nativeStreamCalls = %d, want 12", mock.nativeStreamCalls)
		}
	})
}

func TestCmdExperimentToolRouteDetectsSilentDivergence(t *testing.T) {
	answers := buildMockToolRouteAnswers(t, 7, 2, 2, nil)
	mock := startMockToolRouteServer(t, "ollama", "diverge_prose", answers)
	outPath := filepath.Join(t.TempDir(), "diverged.json")
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", mock.server.URL,
			"-k", "2", "--aa-pairs", "2", "--out", outPath, "--display", "json",
		})
	})
	if code != exitGates {
		t.Fatalf("exit=%d want %d (stderr=%s)", code, exitGates, stderr)
	}
	var rep experiment.ToolRouteReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rep.Status != experiment.ToolRouteStatusDiverged || rep.PilotDecision != experiment.ToolRouteDecisionGo {
		t.Fatalf("status=%s decision=%s paired=%+v", rep.Status, rep.PilotDecision, rep.Paired)
	}
	if rep.Paired.ArmBOnlyFailureModes["prose_channel"] != 12 || rep.Paired.DiscordantFamilies != 6 {
		t.Fatalf("paired=%+v", rep.Paired)
	}
	_, rErr, rCode := replayTiming(t, outPath, "--display", "plain")
	if rCode != exitGates {
		t.Fatalf("replay exit=%d want %d (err=%s)", rCode, exitGates, rErr)
	}
}

func TestCmdExperimentToolRouteStopsOnDroppedFrameFault(t *testing.T) {
	answers := buildMockToolRouteAnswers(t, 7, 2, 2, nil)
	mock := startMockToolRouteServer(t, "ollama", "fault_dropped_frame", answers)
	outPath := filepath.Join(t.TempDir(), "fault.json")
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", mock.server.URL,
			"-k", "2", "--aa-pairs", "2", "--out", outPath, "--display", "json",
		})
	})
	if code != exitUnresolved {
		t.Fatalf("exit=%d want %d (stderr=%s)", code, exitUnresolved, stderr)
	}
	var rep experiment.ToolRouteReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rep.Status != experiment.ToolRouteStatusRouteFault || rep.PilotDecision != experiment.ToolRouteDecisionGo {
		t.Fatalf("status=%s decision=%s", rep.Status, rep.PilotDecision)
	}
	if rep.RouteFault == nil || !rep.RouteFault.StoppedEarly || rep.ArmB.Failed != 0 || rep.ArmB.RouteFaults != 1 {
		t.Fatalf("fault=%+v armB=%+v", rep.RouteFault, rep.ArmB)
	}
	if mock.oaiStreamCalls != 1 {
		t.Fatalf("expected stop after first fault (1 call), got %d calls", mock.oaiStreamCalls)
	}
	_, rErr, rCode := replayTiming(t, outPath, "--display", "plain")
	if rCode != exitUnresolved {
		t.Fatalf("replay exit=%d want %d (err=%s)", rCode, exitUnresolved, rErr)
	}
}

func TestCmdExperimentToolRouteNoisyAAControl(t *testing.T) {
	answers := buildMockToolRouteAnswers(t, 7, 1, 2, nil)
	mock := startMockToolRouteServer(t, "ollama", "noisy_aa", answers)
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", mock.server.URL,
			"-k", "1", "--aa-pairs", "2", "--display", "json",
		})
	})
	if code != exitUnresolved {
		t.Fatalf("exit=%d want %d (stderr=%s)", code, exitUnresolved, stderr)
	}
	var rep experiment.ToolRouteReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rep.Status != experiment.ToolRouteStatusInconclusive || rep.AAControl == nil || !rep.AAControl.Noisy {
		t.Fatalf("status=%s aa=%+v", rep.Status, rep.AAControl)
	}
}

func TestCmdExperimentToolRouteLlamaServerAndSavedCatalog(t *testing.T) {
	dir := t.TempDir()
	catPath := writeFixtureMCPCatalogFile(t, dir, "tools.json", 4, "secret_mcp", false)
	parsedCat, err := experiment.LoadToolCatalog(catPath)
	if err != nil {
		t.Fatalf("LoadToolCatalog: %v", err)
	}
	answers := buildMockToolRouteAnswers(t, 7, 2, 2, parsedCat.Tools)
	mock := startMockToolRouteServer(t, "llama-server", "agree", answers)

	outPath := filepath.Join(dir, "llama-catalog.json")
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3.gguf", "--live", "--backend", "llama-server", "--endpoint", mock.server.URL,
			"--catalog", catPath, "--tool-choice", "auto", "--parallel-tool-calls", "false",
			"-k", "2", "--aa-pairs", "2", "--out", outPath, "--display", "json",
		})
	})
	if code != exitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if strings.Contains(stdout, "secret_mcp") || strings.Contains(stdout, "Secret private tool") {
		t.Fatalf("privacy leak: catalog tool name/description appeared in report")
	}
	if mock.seenToolChoice != "auto" || mock.seenExtensions == 0 {
		t.Fatalf("expected llama-server tool_choice=auto and sampler extensions, got tc=%q ext=%d",
			mock.seenToolChoice, mock.seenExtensions)
	}
	var rep experiment.ToolRouteReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rep.Plan.Catalog == nil || rep.Plan.Catalog.ToolCount != 4 || rep.Status != experiment.ToolRouteStatusAgreed {
		t.Fatalf("catalog/status mismatch: %+v", rep.Plan.Catalog)
	}
}

func TestCmdExperimentToolRouteRejectsBadEndpointsAndUsage(t *testing.T) {
	_, _, code := captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--live", "--backend", "ollama", "--endpoint", "https://remote.example.com",
		})
	})
	if code != exitUsage {
		t.Fatalf("remote endpoint exit=%d, want %d", code, exitUsage)
	}
	_, _, code = captureCommandOutput(t, func() int {
		return cmdExperiment(t.Context(), []string{
			"tool-route", "qwen3:8b", "--endpoint", "http://127.0.0.1:11434",
		})
	})
	if code != exitUsage {
		t.Fatalf("--endpoint without --live exit=%d, want %d", code, exitUsage)
	}
}
