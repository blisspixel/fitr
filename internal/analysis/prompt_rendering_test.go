package analysis

import (
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
)

func TestPromptRenderingEmptyTasksOmitted(t *testing.T) {
	noTasks := completedTestRecord(t)
	report, err := FromRecord(noTasks)
	if err != nil {
		t.Fatal(err)
	}
	if report.PromptRendering != nil {
		t.Fatalf("record without task evidence should not carry prompt_rendering: %+v", report.PromptRendering)
	}
}

func TestPromptRenderingDerivedFromProvenance(t *testing.T) {
	cases := []struct {
		name, protocol, backend, runtime, wantCompletion, wantChat string
	}{
		{"llama-server", record.BackendProtocolLlamaServerNative, "llama-server", "llama-server b12977", "native_completion_plain", "chat_completions_template"},
		{"ollama", record.BackendProtocolOllama, "ollama", "ollama 0.40.4", "ollama_generate_template", "ollama_chat_template"},
		{"openai", record.BackendProtocolOpenAICompatible, "openai", "openai-compat 0.34.0", "openai_completions_or_chat_fallback", "openai_chat_completions"},
		{"unobserved", "custom.protocol.v1", "custom", "custom-runtime", "unobserved", "unobserved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := handRecord(validUncachedSamples(1))
			r.CodeWrite = []eval.ExecResult{{Outcome: eval.OutcomePass, Pass: true}}
			r.Manifest.Provenance = &record.RunProvenance{BackendProtocol: tc.protocol}
			r.Manifest.Model.Backend = tc.backend
			r.Manifest.Model.Runtime = tc.runtime
			r.Device.Runtime = tc.runtime
			got := fromValidatedRecord(r)
			if got.PromptRendering == nil || got.PromptRendering.Summary == "" ||
				got.PromptRendering.CompletionTasks != tc.wantCompletion || got.PromptRendering.ChatTasks != tc.wantChat {
				t.Fatalf("prompt rendering = %+v, want completion=%q chat=%q", got.PromptRendering, tc.wantCompletion, tc.wantChat)
			}
		})
	}
}
