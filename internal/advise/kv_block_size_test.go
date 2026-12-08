package advise

import (
	"math"
	"strings"
	"testing"
)

// Upstream source of truth: llama.cpp 4a89937354190cef5a97baf8eeb17336105eb72d
// ggml/src/ggml-common.h:194-256 (block_q4_0=18/32, block_q4_1=20/32, block_q8_0=34/32)
// src/llama-kv-cache.cpp:1280-1282 (ggml_row_size(type, n_embd_k_gqa*kv_size)).
func TestKVBlockRowBytesMatchesGGMLRowSize(t *testing.T) {
	type rowCase struct {
		dtype    string
		elements int
		want     int64
	}
	cases := []rowCase{
		// f16 / bf16: 2 bytes per element, block size 1
		{dtype: "f16", elements: 128, want: 256},
		{dtype: "bf16", elements: 256, want: 512},
		{dtype: "f16", elements: 576, want: 1152},
		// f32: 4 bytes per element, block size 1
		{dtype: "f32", elements: 128, want: 512},
		{dtype: "f32", elements: 256, want: 1024},
		{dtype: "f32", elements: 576, want: 2304},
		// q8_0: QK8_0 = 32, sizeof(block_q8_0) = 34 (ggml_half d + 32 int8)
		{dtype: "q8_0", elements: 128, want: 136},
		{dtype: "q8_0", elements: 256, want: 272},
		{dtype: "q8_0", elements: 576, want: 612},
		{dtype: "q8", elements: 128, want: 136},
		// q4_0: QK4_0 = 32, sizeof(block_q4_0) = 18 (ggml_half d + 16 packed bytes)
		{dtype: "q4_0", elements: 128, want: 72},
		{dtype: "q4_0", elements: 256, want: 144},
		{dtype: "q4_0", elements: 576, want: 324},
		// q4_1: QK4_1 = 32, sizeof(block_q4_1) = 20 (2*ggml_half + 16 packed bytes)
		{dtype: "q4_1", elements: 128, want: 80},
		{dtype: "q4_1", elements: 256, want: 160},
		{dtype: "q4_1", elements: 576, want: 360},
	}
	for _, tc := range cases {
		got, ok := KVRowBytes(tc.dtype, tc.elements)
		if !ok || got != tc.want {
			t.Errorf("KVRowBytes(%q, %d) = %d, %v; want %d, true", tc.dtype, tc.elements, got, ok, tc.want)
		}
	}

	// Non-multiple-of-32 row lengths must be refused for 32-element quantized blocks,
	// matching ggml_row_size's ne % blck_size == 0 invariant.
	for _, dtype := range []string{"q8_0", "q4_0", "q4_1"} {
		if got, ok := KVRowBytes(dtype, 48); ok || got != 0 {
			t.Errorf("KVRowBytes(%q, 48) = %d, %v; want refusal (0, false)", dtype, got, ok)
		}
		if got, ok := KVRowBytes(dtype, 0); ok || got != 0 {
			t.Errorf("KVRowBytes(%q, 0) = %d, %v; want refusal (0, false)", dtype, got, ok)
		}
	}
	if got, ok := KVRowBytes("mystery", 128); ok || got != 0 {
		t.Errorf("KVRowBytes(mystery, 128) = %d, %v; want refusal (0, false)", got, ok)
	}
}

func TestKVBlockQwen3_8BQuantizedProjections(t *testing.T) {
	// Qwen3-8B: 36 layers, 8 KV heads, head_dim 128 -> 73,728 K+V elements/token.
	qwen3_8B := Arch{
		Name:      "qwen3",
		Blocks:    36,
		Heads:     32,
		KVHeads:   8,
		Embed:     4096,
		KeyLength: 128,
		ValLength: 128,
		MaxCtx:    40960,
	}
	cases := []struct {
		ctx      int
		dtype    string
		wantByte int64
		wantGiB  float64
	}{
		{ctx: 32768, dtype: "q8_0", wantByte: 2566914048, wantGiB: 2.390625},
		{ctx: 32768, dtype: "q4_0", wantByte: 1358954496, wantGiB: 1.265625},
		{ctx: 32768, dtype: "q4_1", wantByte: 1509949440, wantGiB: 1.40625},
		{ctx: 131072, dtype: "q8_0", wantByte: 10267656192, wantGiB: 9.5625},
		{ctx: 131072, dtype: "q4_0", wantByte: 5435817984, wantGiB: 5.0625},
		{ctx: 131072, dtype: "q4_1", wantByte: 6039797760, wantGiB: 5.625},
	}
	for _, tc := range cases {
		elem, ok := KVElemBytes(tc.dtype)
		if !ok {
			t.Fatalf("KVElemBytes(%q) unexpectedly failed", tc.dtype)
		}
		got, ok := ProjectKVBytes(qwen3_8B, tc.ctx, elem)
		if !ok {
			t.Fatalf("ProjectKVBytes(%s, ctx=%d) unavailable", tc.dtype, tc.ctx)
		}
		if got != tc.wantByte {
			t.Errorf("Qwen3-8B %s at ctx=%d: got %d bytes (%.3f GiB), want %d bytes (%.3f GiB)",
				tc.dtype, tc.ctx, got, float64(got)/GiB, tc.wantByte, tc.wantGiB)
		}
		gotGiB := float64(got) / GiB
		if math.Abs(gotGiB-tc.wantGiB) > 1e-9 {
			t.Errorf("Qwen3-8B %s at ctx=%d: GiB = %.9f, want %.9f", tc.dtype, tc.ctx, gotGiB, tc.wantGiB)
		}
	}
}

func TestKVBlockIndependentCacheVisitsComponentFixture(t *testing.T) {
	// Cross-check against #145's component-only descriptor (4 KV heads, head_dim 256,
	// K and V tensors, 14 cache-owning visits, Q8_0):
	// 4 * 256 * 2 * 14 * (34/32) = 30,464 bytes/token -> 7.4375 GiB at 262,144 tokens.
	// This checks only the block-scale arithmetic for explicit cache-owning visits;
	// unknown cache ownership remains withheld in Arch/UnsizableReason.
	elem, ok := KVElemBytes("q8_0")
	if !ok {
		t.Fatal("KVElemBytes(q8_0) failed")
	}
	cacheOwning := Arch{
		Blocks:    14,
		Heads:     16,
		KVHeads:   4,
		Embed:     4096,
		KeyLength: 256,
		ValLength: 256,
		MaxCtx:    262144,
	}
	perTok := cacheOwning.kvBytesPerToken(elem)
	if perTok != 30464 {
		t.Fatalf("per-token Q8_0 bytes = %.0f, want 30464 (28672 omits ggml block scales)", perTok)
	}
	total, ok := ProjectKVBytes(cacheOwning, 262144, elem)
	if !ok {
		t.Fatal("ProjectKVBytes unavailable")
	}
	const wantTotal int64 = 30464 * 262144 // 7,985,954,816 bytes = 7.4375 GiB
	if total != wantTotal {
		t.Fatalf("total Q8_0 bytes = %d (%.4f GiB), want %d (7.4375 GiB)", total, float64(total)/GiB, wantTotal)
	}
}

func TestKVBlockRefusesNonMultipleOf32HeadRowForQuantizedCache(t *testing.T) {
	// 1 KV head * 48 head_dim = 48 elements/row, which is not a multiple of QK8_0 (32).
	unaligned := Arch{
		Blocks:    8,
		Heads:     4,
		KVHeads:   1,
		Embed:     192,
		KeyLength: 48,
		ValLength: 48,
		MaxCtx:    4096,
	}
	if _, ok := ProjectKVBytes(unaligned, 4096, 2); !ok {
		t.Fatal("f16 should size 48-element row normally")
	}
	for _, dtype := range []string{"q8_0", "q4_0", "q4_1"} {
		elem, ok := KVElemBytes(dtype)
		if !ok {
			t.Fatalf("KVElemBytes(%q) failed", dtype)
		}
		if got, ok := ProjectKVBytes(unaligned, 4096, elem); ok || got != 0 {
			t.Errorf("ProjectKVBytes(%s, 48-elem row) = %d, %v; want refusal (0, false)", dtype, got, ok)
		}
	}
}

func TestKVBlockRemedyAccountsForQ8ScaleOverhead(t *testing.T) {
	// llama8B has 32 layers * 8 KV heads * 256 K+V = 65,536 elements/token.
	// At q8_0 (34/32 B/elem), that is 69,632 B/token.
	// With 3 GiB KV room: 3*GiB / 69632 = 46260.7 -> 46080 (rounded to 256), not 49152.
	r := Evaluate(Input{
		Model: "llama3.1:8b", Quant: "Q4_K_M",
		WeightsB: 5 * GiB, HaveGB: 8, HaveSrc: "--vram-gb",
		Ctx: 131072, Arch: llama8B(), Backend: "ollama",
	})
	if r.Tier != LowMemory {
		t.Fatalf("tier = %s (%s), want low_memory", r.Tier, r.Why)
	}
	if !strings.Contains(r.KVRemedy, "46080") {
		t.Fatalf("kv remedy = %q, want 46080 tokens (accounts for q8_0 block scales)", r.KVRemedy)
	}
	if strings.Contains(r.KVRemedy, "49152") {
		t.Fatalf("kv remedy = %q, must not overstate q8_0 window as 49152", r.KVRemedy)
	}
}
