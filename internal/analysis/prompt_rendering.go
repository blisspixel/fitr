package analysis

import (
	"strings"

	"github.com/blisspixel/fitr/internal/record"
)

// PromptRendering identifies which prompt-formatting path the sealed run's
// backend used for completion-style checks vs. chat/tool tasks. Derived at load
// time from validated provenance; never persisted back into schema-6 records.
type PromptRendering struct {
	CompletionTasks string `json:"completion_tasks,omitempty"`
	ChatTasks       string `json:"chat_tasks,omitempty"`
	Summary         string `json:"summary,omitempty"`
}

func promptRenderingFrom(result *record.Record) *PromptRendering {
	if result == nil || !hasTaskEvidence(result) {
		return nil
	}
	switch resolveRenderingBackend(result) {
	case "llama-server":
		return &PromptRendering{
			CompletionTasks: "native_completion_plain",
			ChatTasks:       "chat_completions_template",
			Summary:         "coding and checks use plain /completion; tool loops use /v1/chat/completions",
		}
	case "ollama":
		return &PromptRendering{
			CompletionTasks: "ollama_generate_template",
			ChatTasks:       "ollama_chat_template",
			Summary:         "coding and checks use /api/generate; tool loops use /api/chat",
		}
	case "openai":
		return &PromptRendering{
			CompletionTasks: "openai_completions_or_chat_fallback",
			ChatTasks:       "openai_chat_completions",
			Summary:         "coding and checks use /v1/completions with /v1/chat/completions fallback; tool loops use /v1/chat/completions",
		}
	default:
		return &PromptRendering{
			CompletionTasks: "unobserved",
			ChatTasks:       "unobserved",
			Summary:         "prompt rendering path unobserved",
		}
	}
}

func hasTaskEvidence(result *record.Record) bool {
	return len(result.CodeWrite) > 0 || len(result.CodeFix) > 0 ||
		len(result.Tools) > 0 || len(result.Checks) > 0 ||
		result.Withdrawal != nil || result.Agentic != nil
}

func resolveRenderingBackend(result *record.Record) string {
	if result.Manifest != nil {
		if result.Manifest.Provenance != nil {
			switch result.Manifest.Provenance.BackendProtocol {
			case record.BackendProtocolLlamaServerNative:
				return "llama-server"
			case record.BackendProtocolOllama:
				return "ollama"
			case record.BackendProtocolOpenAICompatible:
				return "openai"
			}
		}
		if b := normalizeBackendName(result.Manifest.Model.Backend); b != "" {
			return b
		}
		if b := normalizeBackendName(result.Manifest.Model.Runtime); b != "" {
			return b
		}
	}
	return normalizeBackendName(result.Device.Runtime)
}

func normalizeBackendName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "llama-server" || s == "llamaserver" || strings.HasPrefix(s, "llama-server "):
		return "llama-server"
	case s == "ollama" || strings.HasPrefix(s, "ollama "):
		return "ollama"
	case s == "openai" || s == "openai-compatible" || s == "openai-compat" || strings.HasPrefix(s, "openai-compat "):
		return "openai"
	default:
		return ""
	}
}
