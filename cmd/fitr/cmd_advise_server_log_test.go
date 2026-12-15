package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/advise"
)

func TestAdviseServerLogJSONAndText(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "llama.log")
	content := "main: build: b12774 (94be107)\nllama_context: n_ctx = 65536\n" +
		"load_tensors: ROCm0 model buffer size = 1024.00 MiB\n" +
		"ROCm0: failed to allocate 3686.40 MiB compute buffer\n"
	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{"--server-log", logPath, "--display", "json"})
	})
	if code != exitOK {
		t.Fatalf("cmdAdvise --server-log exit=%d out=%s", code, stdout)
	}
	var rec advise.RuntimeBuffersReceipt
	if err := json.Unmarshal([]byte(stdout), &rec); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if rec.Schema != advise.RuntimeBuffersSchema || rec.Context != 65536 || rec.FailedAllocation == nil || rec.FailedAllocation.Kind != "compute" {
		t.Fatalf("unexpected receipt: %+v", rec)
	}

	textOut, _, code := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{"--server-log", logPath, "--display", "plain"})
	})
	if code != exitOK || !strings.Contains(textOut, "lever_hint") || !strings.Contains(textOut, "-ub") {
		t.Fatalf("plain output missing lever hint: code=%d out=%s", code, textOut)
	}
}

func TestAdviseModelWithServerLogB12774DryRunReconciliation(t *testing.T) {
	ggufPath := writeMiniGGUF(t)
	dir := t.TempDir()

	// b12774 dry-run 0.00 MiB probe (with compute rows) + real Vulkan/CPU_Mapped load.
	logB12774 := filepath.Join(dir, "b12774.log")
	writeTextFile(t, logB12774, `main: build: b12774 (1715275)
load_tensors: Vulkan0 model buffer size = 0.00 MiB
llama_kv_cache: Vulkan0 KV buffer size = 0.00 MiB
llama_context: Vulkan0 compute buffer size = 21.51 MiB
llama_context: Vulkan_Host compute buffer size = 12.52 MiB
llama_context: n_ctx = 8192
load_tensors: Vulkan0 model buffer size = 98.87 MiB
load_tensors: CPU_Mapped model buffer size = 28.69 MiB
llama_kv_cache: type_k = f16, type_v = f16
llama_kv_cache: Vulkan0 KV buffer size = 180.00 MiB
llama_context: Vulkan0 compute buffer size = 21.51 MiB
llama_context: Vulkan_Host compute buffer size = 12.52 MiB
`)
	jsonOut, _, code := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{
			ggufPath, "--server-log", logB12774, "--ctx", "8192", "--vram-gb", "24", "--display", "json",
		})
	})
	if code != exitOK {
		t.Fatalf("combined advise b12774 exit=%d out=%s", code, jsonOut)
	}
	var rep advise.Report
	if err := json.Unmarshal([]byte(jsonOut), &rep); err != nil {
		t.Fatalf("decode advise report: %v\n%s", err, jsonOut)
	}
	if rep.RuntimeBuffers == nil || rep.BufferReconciliation == nil {
		t.Fatalf("expected runtime_buffers and buffer_reconciliation in combined JSON: %+v", rep)
	}
	if len(rep.RuntimeBuffers.Buffers) != 5 || rep.BufferReconciliation.Coverage != "complete" {
		t.Fatalf("b12774 reconciliation unexpected: buffers=%d rec=%+v", len(rep.RuntimeBuffers.Buffers), rep.BufferReconciliation)
	}
	textOut, _, textCode := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{
			ggufPath, "--server-log", logB12774, "--ctx", "8192", "--vram-gb", "24", "--display", "plain",
		})
	})
	if textCode != exitOK || !strings.Contains(textOut, "b12774") || !strings.Contains(textOut, "coverage=complete") || !strings.Contains(textOut, "delta=") {
		t.Fatalf("combined plain output missing reconciliation details:\n%s", textOut)
	}
}

func TestAdviseModelWithServerLogB12359MLAAndB12977Failure(t *testing.T) {
	ggufPath := writeMiniGGUF(t)
	mlaGGUF := writeMiniMLAGGUF(t)
	dir := t.TempDir()

	// b12359 ROCm + indexer KV paired with an MLA/unsizable GGUF (KV projection withheld, runtime buffers still shown).
	logB12359 := filepath.Join(dir, "b12359.log")
	writeTextFile(t, logB12359, `main: build: b12359 (a1b2c3d)
llama_context: n_ctx = 65536
load_tensors: ROCm0 model buffer size = 148480.00 MiB
llama_kv_cache: type_k = q8_0, type_v = q8_0
llama_kv_cache: ROCm0 KV buffer size = 11264.00 MiB
llama_kv_cache: ROCm0 indexer KV buffer size = 512.00 MiB
llama_context: ROCm0 compute buffer size = 3072.00 MiB
`)
	mlaOut, _, mlaCode := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{
			mlaGGUF, "--server-log", logB12359, "--ctx", "65536", "--vram-gb", "176", "--display", "json",
		})
	})
	if mlaCode != exitOK {
		t.Fatalf("MLA advise b12359 exit=%d out=%s", mlaCode, mlaOut)
	}
	var mlaRep advise.Report
	if err := json.Unmarshal([]byte(mlaOut), &mlaRep); err != nil {
		t.Fatalf("decode MLA advise report: %v", err)
	}
	if mlaRep.Tier != advise.Skip || mlaRep.BufferReconciliation == nil || mlaRep.BufferReconciliation.Coverage != "complete" {
		t.Fatalf("MLA combined report unexpected: tier=%q rec=%+v", mlaRep.Tier, mlaRep.BufferReconciliation)
	}

	// b12977 failed compute allocation alongside model projection.
	logB12977 := filepath.Join(dir, "b12977.log")
	writeTextFile(t, logB12977, `main: build: b12977 (1579b02)
llama_context: n_ctx = 1048576
load_tensors: ROCm0 model buffer size = 159.90 GiB
ROCm0: failed to allocate 3686.40 MiB compute buffer
`)
	failOut, _, _ := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{
			ggufPath, "--server-log", logB12977, "--ctx", "8192", "--vram-gb", "24", "--display", "plain",
		})
	})
	if !strings.Contains(failOut, "failed alloc") || !strings.Contains(failOut, "coverage=incomplete") || !strings.Contains(failOut, "-ub") {
		t.Fatalf("b12977 failed allocation text output unexpected:\n%s", failOut)
	}
}

func writeTextFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeMiniMLAGGUF(t *testing.T) string {
	t.Helper()
	buf := new(bytes.Buffer)
	buf.WriteString("GGUF")
	binary.Write(buf, binary.LittleEndian, uint32(3))
	binary.Write(buf, binary.LittleEndian, uint64(0))
	kvs := []struct {
		k string
		v uint64
	}{
		{"deepseek2.block_count", 60},
		{"deepseek2.embedding_length", 5120},
		{"deepseek2.attention.head_count", 32},
		{"deepseek2.attention.head_count_kv", 32},
		{"deepseek2.attention.kv_lora_rank", 512},
		{"deepseek2.context_length", 65536},
	}
	binary.Write(buf, binary.LittleEndian, uint64(len(kvs)+1))
	writeGGUFString(buf, "general.architecture")
	binary.Write(buf, binary.LittleEndian, uint32(8))
	writeGGUFString(buf, "deepseek2")
	for _, kv := range kvs {
		writeGGUFString(buf, kv.k)
		binary.Write(buf, binary.LittleEndian, uint32(10))
		binary.Write(buf, binary.LittleEndian, kv.v)
	}
	path := filepath.Join(t.TempDir(), "mla-Q4_K_M.gguf")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
