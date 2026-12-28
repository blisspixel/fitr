package main

import (
	"testing"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
)

func TestAttachThinkingModeByBackendAndControls(t *testing.T) {
	gptControls := &ollama.ThinkingControls{
		Values:  []ollama.ThinkingValue{ollama.ThinkingLevel("low"), ollama.ThinkingLevel("medium"), ollama.ThinkingLevel("high")},
		Default: ollama.ThinkingLevel("medium"),
	}
	run := &runExecution{
		backend: &inventoryBackend{name: "ollama"},
		resolved: resolvedRunModel{
			Info: ollama.ModelInfo{Name: "gpt-oss:20b", Thinking: gptControls},
		},
		result: &Result{},
	}
	if err := run.attachThinkingMode(); err != nil {
		t.Fatalf("attachThinkingMode(gpt-oss): %v", err)
	}
	if run.result.ThinkingMode == nil ||
		run.result.ThinkingMode.Schema != record.ThinkingModeSchema ||
		run.result.ThinkingMode.Requested != "false" ||
		run.result.ThinkingMode.Resolved != "low" ||
		!run.result.ThinkingMode.CannotDisable {
		t.Fatalf("unexpected ThinkingMode: %+v", run.result.ThinkingMode)
	}

	unadv := &runExecution{
		backend:  &inventoryBackend{name: "ollama"},
		resolved: resolvedRunModel{Info: ollama.ModelInfo{Name: "legacy-model"}},
		result:   &Result{},
	}
	if err := unadv.attachThinkingMode(); err != nil {
		t.Fatalf("attachThinkingMode(not_advertised): %v", err)
	}
	if unadv.result.ThinkingMode == nil || unadv.result.ThinkingMode.Status != ollama.ThinkingStatusNotAdvertised || unadv.result.ThinkingMode.Resolved != "" {
		t.Fatalf("unexpected not_advertised ThinkingMode: %+v", unadv.result.ThinkingMode)
	}

	llama := &runExecution{
		backend:  &inventoryBackend{name: "llama-server"},
		resolved: resolvedRunModel{Info: ollama.ModelInfo{Name: "model.gguf"}},
		result:   &Result{},
	}
	if err := llama.attachThinkingMode(); err != nil {
		t.Fatalf("attachThinkingMode(llama-server): %v", err)
	}
	if llama.result.ThinkingMode != nil {
		t.Fatalf("non-ollama backend should omit ThinkingMode, got %+v", llama.result.ThinkingMode)
	}
}
