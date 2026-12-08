package advise

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLlamaLoadLogsAcrossThreeBuildsAndDryRunEpoch(t *testing.T) {
	// Build 1: dry-run 0.00 MiB probe followed by real ROCm0 + ROCm_Host load.
	log1 := `
main: build: b12774 (94be107)
load_tensors: ROCm0 model buffer size = 0.00 MiB
llama_context: n_ctx = 655360
load_tensors: ROCm0 model buffer size = 163745.88 MiB
load_tensors: ROCm_Host model buffer size = 1020.43 MiB
llama_kv_cache: type_k = q8_0, type_v = q8_0
llama_kv_cache: ROCm0 KV buffer size = 10681.15 MiB
llama_kv_cache: ROCm0 indexer KV buffer size = 512.00 MiB
llama_context: ROCm0 compute buffer size = 3072.00 MiB
`
	r1 := ParseLlamaLoadLog([]byte(log1))
	if r1.Schema != RuntimeBuffersSchema || r1.Context != 655360 || r1.UnparsedLines != 0 {
		t.Fatalf("r1 header unexpected: %+v", r1)
	}
	if len(r1.Buffers) != 5 {
		t.Fatalf("dry-run 0.00 MiB should have been reset; got %d buffers: %+v", len(r1.Buffers), r1.Buffers)
	}

	// Build 2: CUDA build with failed compute allocation.
	log2 := `
version: b11900 (abcd123)
llama_context: n_ctx = 1048576
load_tensors: CUDA0 model buffer size = 159.90 GiB
ROCm0: failed to allocate 3686.40 MiB compute buffer
`
	r2 := ParseLlamaLoadLog([]byte(log2))
	if r2.FailedAllocation == nil || r2.FailedAllocation.Kind != "compute" || !strings.Contains(r2.FailedAllocation.LeverHint, "-ub") {
		t.Fatalf("expected failed compute allocation with -ub hint, got %+v", r2.FailedAllocation)
	}

	// Build 3: unknown buffer line format increments unparsed_lines without fabricating zero.
	log3 := `
version: b13500 (9999aaa)
llama_context: weird new format buffer size = ??? bananas
`
	r3 := ParseLlamaLoadLog([]byte(log3))
	if r3.UnparsedLines != 1 || len(r3.Buffers) != 0 {
		t.Fatalf("expected unparsed_lines=1 and 0 buffers, got %+v", r3)
	}
}

func TestReconcileRuntimeBuffersAndIncompleteCoverage(t *testing.T) {
	full := ParseLlamaLoadLog([]byte(`
llama_context: n_ctx = 65536
load_tensors: ROCm0 model buffer size = 10240.00 MiB
llama_kv_cache: type_k = q8_0, type_v = q8_0
llama_kv_cache: ROCm0 KV buffer size = 2048.00 MiB
`))
	rec := ReconcileRuntimeBuffers(map[string]int64{
		"model": 10 * 1024 * 1024 * 1024,
		"kv":    1800 * 1024 * 1024,
	}, 65536, "q8_0", "q8_0", full)
	if rec.Coverage != "complete" || len(rec.Components) != 2 {
		t.Fatalf("reconciliation = %+v, want complete with 2 components", rec)
	}
	if !rec.Components[1].Superseded || *rec.Components[1].DeltaBytes <= 0 {
		t.Fatalf("expected superseded KV reconciliation with positive delta, got %+v", rec.Components[1])
	}

	modelOnly := ParseLlamaLoadLog([]byte(`load_tensors: ROCm0 model buffer size = 10240.00 MiB`))
	inc := ReconcileRuntimeBuffers(map[string]int64{"model": 10 << 30}, 65536, "q8_0", "q8_0", modelOnly)
	if inc.Coverage != "incomplete" {
		t.Fatalf("model-only receipt must report incomplete coverage, got %+v", inc)
	}
}

func TestLoopedAttentionSenseNovaFixtureExactBytes(t *testing.T) {
	// 14 independent full-attention visits, 4 KV heads of 256 elements, Q8_0 K&V, 262,144 positions:
	// 14 * 2 * (1024/32 * 34) = 30,464 B/tok = 7,985,954,816 B = 7.4375 GiB.
	ind := ProjectLoopedAttentionKV(LoopedAttentionDescriptor{
		PhysicalLayers: 32, LogicalVisits: 56,
		StoredFullAttentionLayers: 8, FullAttentionCacheVisits: 14,
		CacheOwnership: "independent_per_visit",
		KVHeads:        4, HeadDim: 256, KType: "q8_0", VType: "q8_0", ContextPositions: 262144,
	})
	if !ind.Resolved || ind.BytesPerToken != 30464 || ind.TotalBytes != 7985954816 {
		t.Fatalf("independent visits = %+v, want 30464 B/tok and 7985954816 B (7.4375 GiB)", ind)
	}

	// Control: 8 stored layers -> 4.25 GiB (4,563,402,752 B).
	shared := ProjectLoopedAttentionKV(LoopedAttentionDescriptor{
		PhysicalLayers: 32, LogicalVisits: 56,
		StoredFullAttentionLayers: 8, FullAttentionCacheVisits: 14,
		CacheOwnership: "shared_per_stored_layer",
		KVHeads:        4, HeadDim: 256, KType: "q8_0", VType: "q8_0", ContextPositions: 262144,
	})
	if !shared.Resolved || shared.TotalBytes != 4563402752 {
		t.Fatalf("shared control = %+v, want 4563402752 B (4.25 GiB)", shared)
	}

	// Unknown cache ownership must stay unresolved.
	unk := ProjectLoopedAttentionKV(LoopedAttentionDescriptor{
		PhysicalLayers: 32, LogicalVisits: 56,
		StoredFullAttentionLayers: 8, FullAttentionCacheVisits: 14,
		CacheOwnership: "unknown",
		KVHeads:        4, HeadDim: 256, KType: "q8_0", VType: "q8_0", ContextPositions: 262144,
	})
	if unk.Resolved {
		t.Fatalf("unknown cache ownership must stay unresolved, got %+v", unk)
	}
}

func TestMLAAndIndexerKeysWithheldFromConventionalFormula(t *testing.T) {
	mla := ArchFromKVs(map[string]any{
		"general.architecture":              "deepseek2",
		"deepseek2.block_count":             float64(60),
		"deepseek2.embedding_length":        float64(5120),
		"deepseek2.attention.head_count":    float64(32),
		"deepseek2.attention.head_count_kv": float64(32),
		"deepseek2.attention.kv_lora_rank":  float64(512),
	})
	if mla.KVReady() {
		t.Fatal("MLA artifact declaring attention.kv_lora_rank must not use conventional KV formula")
	}

	idx := ArchFromKVs(map[string]any{
		"general.architecture":                 "minimax",
		"minimax.block_count":                  float64(64),
		"minimax.embedding_length":             float64(4096),
		"minimax.attention.head_count":         float64(32),
		"minimax.attention.head_count_kv":      float64(8),
		"minimax.attention.indexer.head_count": float64(4),
	})
	if idx.KVReady() {
		t.Fatal("sparse-attention indexer artifact must not use conventional KV formula")
	}
}

func TestReadLlamaLoadLogFileRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadLlamaLoadLogFile(dir); err == nil {
		t.Fatal("expected non-regular path rejection")
	}
	p := filepath.Join(dir, "server.log")
	if err := os.WriteFile(p, []byte("llama_context: n_ctx = 8192\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := ReadLlamaLoadLogFile(p)
	if err != nil || rec.Context != 8192 {
		t.Fatalf("ReadLlamaLoadLogFile err=%v rec=%+v", err, rec)
	}
}
