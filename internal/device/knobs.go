package device

import "sort"

// KnobScope says when a serving setting takes effect.
// KnobStart is read when the serving process starts. A difference is a
// different configuration: the measurements on either side are not one
// run, and a fresh measurement has to come from a process that was
// started with the new value. fitr does not restart that process.
// KnobRequest is carried by the next request and is not that boundary.
//
// OLLAMA_FLASH_ATTENTION and OLLAMA_KV_CACHE_TYPE are the two the
// roadmap records as read only at server start. The other start names
// are serving keys this tree already copies from the server process
// environment or launch arguments. OLLAMA_MODELS is a directory path,
// not a measurement setting. The request names are the ones tune
// already treats as needing no restart.
type KnobScope string

const (
	KnobRequest KnobScope = "request"
	KnobStart   KnobScope = "start"
)

// ServingKnob is one setting whose scope is part of the comparison
// contract. Name is the recorded key, not a second spelling.
type ServingKnob struct {
	Name  string
	Scope KnobScope
	Note  string
}

// ServingKnobs returns the request and start-time settings in print
// order. Callers get a copy.
func ServingKnobs() []ServingKnob {
	return []ServingKnob{
		{Name: "num_ctx", Scope: KnobRequest, Note: "KV cache size; advise already names this. Also --ctx-size"},
		{Name: "num_batch", Scope: KnobRequest, Note: "prefill chunk; quality can move with it. Also -b"},
		{Name: "num_gpu", Scope: KnobRequest, Note: "offload; partial GPU is a RAM benchmark wearing a GPU badge. Also -ngl"},
		{Name: "OLLAMA_FLASH_ATTENTION", Scope: KnobStart, Note: "read at process start; some settings change quality"},
		{Name: "OLLAMA_KV_CACHE_TYPE", Scope: KnobStart, Note: "read at process start; f16, q8_0, and q4_0 are different configurations"},
		{Name: "OLLAMA_NUM_PARALLEL", Scope: KnobStart, Note: "read at process start; slots divide the context window"},
		{Name: "OLLAMA_MAX_LOADED_MODELS", Scope: KnobStart, Note: "read at process start; another resident model contaminates timings"},
		{Name: "OLLAMA_CONTEXT_LENGTH", Scope: KnobStart, Note: "server default context, read at process start; a request can still pass num_ctx"},
		{Name: "OLLAMA_IGPU_ENABLE", Scope: KnobStart, Note: "read at process start; selects the integrated GPU"},
		{Name: "LLAMA_ARG_FIT", Scope: KnobStart, Note: "llama-server launch argument; read when that process starts"},
		{Name: "LLAMA_ARG_CTX_SIZE", Scope: KnobStart, Note: "llama-server context size (-c/--ctx-size); read at process start"},
		{Name: "LLAMA_ARG_N_PARALLEL", Scope: KnobStart, Note: "llama-server slot count (-np/--parallel); divides context per slot"},
		{Name: "LLAMA_ARG_KV_UNIFIED", Scope: KnobStart, Note: "llama-server unified KV cache (-kvu/--kv-unified); read at process start"},
		{Name: "LLAMA_ARG_CACHE_TYPE_K", Scope: KnobStart, Note: "llama-server K cache dtype (-ctk/--cache-type-k); changes memory and quality"},
		{Name: "LLAMA_ARG_CACHE_TYPE_V", Scope: KnobStart, Note: "llama-server V cache dtype (-ctv/--cache-type-v); changes memory and quality"},
		{Name: "LLAMA_ARG_FLASH_ATTN", Scope: KnobStart, Note: "llama-server flash attention (-fa/--flash-attn); read at process start"},
		{Name: "LLAMA_ARG_SWA_FULL", Scope: KnobStart, Note: "llama-server full SWA cache (--swa-full); read at process start"},
		{Name: "LLAMA_ARG_BATCH", Scope: KnobStart, Note: "llama-server batch size (-b/--batch-size); compute buffer and prefill"},
		{Name: "LLAMA_ARG_UBATCH", Scope: KnobStart, Note: "llama-server ubatch size (-ub/--ubatch-size); compute buffer and prefill"},
		{Name: "LLAMA_ARG_LOAD_MODE", Scope: KnobStart, Note: "llama-server load mode (-lm/--load-mode); placement and paging"},
		{Name: "LLAMA_ARG_LAZY_MODE", Scope: KnobStart, Note: "llama-server on-demand tensor reads (-lzm/--lazy-mode)"},
		{Name: "LLAMA_ARG_MLOCK", Scope: KnobStart, Note: "llama-server mlock (--mlock); placement and paging"},
		{Name: "LLAMA_ARG_OVERRIDE_TENSOR", Scope: KnobStart, Note: "llama-server tensor overrides (-ot/--override-tensor); placement"},
		{Name: "LLAMA_ARG_CPU_MOE", Scope: KnobStart, Note: "llama-server MoE CPU offload (-cmoe/--cpu-moe); placement"},
		{Name: "LLAMA_ARG_MOE_CACHE_MIB", Scope: KnobStart, Note: "llama-server expert cache size in MiB (--moe-cache-mib)"},
		{Name: "LLAMA_ARG_MOE_CACHE_CPU_SHARE", Scope: KnobStart, Note: "llama-server CPU share of expert cache misses (--moe-cache-cpu-share)"},
		{Name: "LLAMA_ARG_N_CPU_MOE", Scope: KnobStart, Note: "llama-server MoE CPU layer count (-ncmoe/--n-cpu-moe); placement"},
		{Name: "LLAMA_ARG_SPEC_TYPE", Scope: KnobStart, Note: "llama-server speculative decoding mode (--spec-type); decode speed and identity"},
		{Name: "LLAMA_ARG_MODEL_DRAFT", Scope: KnobStart, Note: "llama-server draft model identity (-md/--model-draft); speculative pairing"},
		{Name: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", Scope: KnobStart, Note: "llama-server draft K cache type"},
		{Name: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", Scope: KnobStart, Note: "llama-server draft V cache type"},
		{Name: "LLAMA_ARG_CHAT_TEMPLATE", Scope: KnobStart, Note: "llama-server inline template digest"},
		{Name: "LLAMA_ARG_CHAT_TEMPLATE_FILE", Scope: KnobStart, Note: "llama-server template path digest"},
		{Name: "LLAMA_ARG_REASONING_BUDGET", Scope: KnobStart, Note: "llama-server reasoning budget"},
		{Name: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", Scope: KnobStart, Note: "llama-server draft GPU offload (-ngld); speculative placement"},
		{Name: "LLAMA_ARG_JINJA", Scope: KnobStart, Note: "llama-server Jinja template parser (--jinja); tool and chat parsing"},
		{Name: "LLAMA_ARG_REASONING_FORMAT", Scope: KnobStart, Note: "llama-server reasoning parser (--reasoning-format); output parsing"},
	}
}

// StartBoundary returns the start-time keys whose observed values differ.
// Equal values, including both absent, are not a boundary. A request
// knob such as num_ctx is never returned.
func StartBoundary(left, right map[string]string) []string {
	var names []string
	for _, knob := range ServingKnobs() {
		if knob.Scope != KnobStart {
			continue
		}
		if left[knob.Name] != right[knob.Name] {
			names = append(names, knob.Name)
		}
	}
	sort.Strings(names)
	return names
}
