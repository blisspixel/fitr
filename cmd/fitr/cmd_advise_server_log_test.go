package main

import (
	"context"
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
