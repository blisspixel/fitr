package advise

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordedRuntimeBuffers(t *testing.T) {
	for _, tc := range []struct {
		tag, build, dtype, device string
		ctx, rows                 int
		kv                        int64
	}{
		{"b9468", "b9468 (354ebac8c)", "q8_0", "Meta()", 81920, 6, 2635*1048576 + 52429},
		{"b10016", "b10016 (32b741c33)", "q4_0", "CUDA0", 262144, 7, 1440 << 20},
		{"b12774", "b12774 (171527522)", "f16", "Vulkan0", 8192, 6, 180 << 20},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			r, err := ReadLlamaLoadLogFile(filepath.Join("testdata", "runtime-buffers", tc.tag+".txt"))
			if err != nil || r.RuntimeBuild != tc.build || r.Context != tc.ctx || r.UnparsedLines != 0 || len(r.Buffers) != tc.rows {
				t.Fatalf("recorded load = %+v, %v", r, err)
			}
			var count int
			for _, b := range r.Buffers {
				if b.Kind == "kv" {
					count++
					if b.KType != tc.dtype || b.VType != tc.dtype || b.Device != tc.device || b.Bytes != uint64(tc.kv) {
						t.Fatalf("KV = %+v", b)
					}
				}
			}
			if count != 1 {
				t.Fatalf("got %d KV allocations", count)
			}
		})
	}
}

func TestLoadLogDoesNotMixSessionsOrTrustSlotContext(t *testing.T) {
	data := `main: build: b10016 (32b741c33)
llama_context: n_ctx = 2048
load_tensors: CPU model buffer size = 3 MiB
llama_kv_cache: type_k = q8_0, type_v = q8_0
CPU: failed to allocate 1024 MiB compute buffer
main: build: b12774 (171527522)
load_tensors: CPU model buffer size = 4 MiB
llama_context: n_ctx = 8192
llama_kv_cache: CPU KV buffer size = 2 MiB
slot load_model: id 0 | new slot, n_ctx = 4096
`
	r := ParseLlamaLoadLog([]byte(data))
	if r.RuntimeBuild != "b12774 (171527522)" || r.Context != 8192 || r.FailedAllocation != nil || len(r.Buffers) != 2 || r.Buffers[1].KType != "" {
		t.Fatalf("mixed sessions: %+v", r)
	}
}

func TestUncertainBuffersCannotReplaceProjections(t *testing.T) {
	load := `llama_context: n_ctx = 4096
load_tensors: CPU model buffer size = 5 MiB
llama_kv_cache: CPU KV buffer size = 4 MiB
`
	for _, extra := range []string{"", "llama_kv_cache: size = 4 MiB, K (f16): 2 MiB, V (f16): 2 MiB\nCPU: failed to allocate 32 MiB compute buffer", "llama_kv_cache: weird buffer size = 90", "llama_context: n_ctx = 4.5"} {
		r := ParseLlamaLoadLog([]byte(load + extra))
		rec := ReconcileRuntimeBuffers(map[string]int64{"kv": 1024}, 4096, "f16", "f16", r)
		for _, c := range rec.Components {
			if c.Superseded {
				t.Errorf("uncertain allocation superseded %s with %q", c.Kind, extra)
			}
		}
	}
	r := ParseLlamaLoadLog([]byte(load + strings.Repeat("x", 300<<10)))
	if r.UnparsedLines == 0 {
		t.Error("truncated scanner looked complete")
	}
	r = ParseLlamaLoadLog([]byte("llama_context: n_ctx = 12345.9"))
	if r.Context != 0 {
		t.Fatalf("coerced malformed context to %d", r.Context)
	}
}

func TestRuntimeBufferArithmeticRefusesOverflow(t *testing.T) {
	r := RuntimeBuffersReceipt{Buffers: []RuntimeBufferEntry{{Kind: "model", Bytes: math.MaxInt64}, {Kind: "model", Bytes: 1}}}
	rec := ReconcileRuntimeBuffers(map[string]int64{"model": 5}, 0, "", "", r)
	if len(rec.Components) != 1 || rec.Components[0].RuntimeBytes != nil || rec.Components[0].DeltaBytes != nil {
		t.Errorf("saturated sum became a measurement: %+v", rec)
	}
	for _, d := range []LoopedAttentionDescriptor{
		{CacheOwnership: "independent_per_visit", FullAttentionCacheVisits: math.MaxInt, KVHeads: 4, HeadDim: 256, KType: "f16", VType: "f16", ContextPositions: 1},
		{CacheOwnership: "independent_per_visit", FullAttentionCacheVisits: 1, KVHeads: math.MaxInt/4 + 2, HeadDim: 8, KType: "f16", VType: "f16", ContextPositions: 1},
	} {
		if got := ProjectLoopedAttentionKV(d); got.Resolved {
			t.Errorf("wrapped dimensions: %+v", got)
		}
	}
}

func TestOperatorLogAloneDoesNotBindGGUF(t *testing.T) {
	r := ParseLlamaLoadLog([]byte(`main: build: b12774 (171527522)
llama_context: n_ctx = 8192
load_tensors: CPU model buffer size = 512 MiB
llama_kv_cache: type_k = f16, type_v = f16
llama_kv_cache: CPU KV buffer size = 128 MiB`))
	out := Evaluate(Input{Model: "other", WeightsB: 12345, Ctx: 8192, RuntimeBuffers: &r, HaveGB: 8})
	if out.BufferReconciliation == nil || len(out.BufferReconciliation.Components) < 2 {
		t.Fatal("missing comparisons")
	}
	for _, c := range out.BufferReconciliation.Components {
		if c.Superseded {
			t.Fatal("unbound log superseded an unrelated model")
		}
	}
}

func TestRuntimeShortProbeIsNotAllocation(t *testing.T) {
	r := ParseLlamaLoadLog([]byte("load_tensors: CPU model buffer size = 0.00 MiB\nllama_kv_cache: CPU KV buffer size = 0 MiB"))
	if ReconcileRuntimeBuffers(nil, 0, "", "", r).Coverage != "incomplete" {
		t.Fatal("dry run appeared complete")
	}
}

func TestLogFailureAndNumberBoundaries(t *testing.T) {
	r := ParseLlamaLoadLog([]byte("CPU: failed to allocate 20 MiB compute buffer\nload_tensors: CPU model buffer size = 42 MiB\nllama_context: n_ctx = 8192"))
	if r.FailedAllocation != nil {
		t.Fatal("old failure was applied to a new load")
	}
	r = ParseLlamaLoadLog([]byte("load_tensors: CPU model buffer size = 9007199254740993 B"))
	if len(r.Buffers) != 1 || r.Buffers[0].Bytes != 9007199254740993 {
		t.Fatal("integer byte count lost precision")
	}
}
