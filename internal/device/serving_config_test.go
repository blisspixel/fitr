package device

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/listen"
)

func TestMergeListenerArgvAndEnvPreservesConflictsInsteadOfSilentOverwrite(t *testing.T) {
	prevEnv := readProcEnviron
	prevCmd := readProcCmdline
	t.Cleanup(func() {
		readProcEnviron = prevEnv
		readProcCmdline = prevCmd
	})
	readProcEnviron = func(listen.Endpoint) (map[string]string, error) {
		return map[string]string{
			"LLAMA_ARG_CACHE_TYPE_K": "f16",
			"LLAMA_ARG_N_PARALLEL":   "4",
		}, nil
	}
	readProcCmdline = func(listen.Endpoint) ([]string, error) {
		return []string{
			"/usr/bin/llama-server",
			"-ctk", "q8_0",
			"-c", "65536",
		}, nil
	}

	merged, err := readListenerEnviron("http://127.0.0.1:8080")
	if err != nil {
		t.Fatalf("readListenerEnviron: %v", err)
	}
	argvVal, envVal, isConflict := ParseArgvEnvConflict(merged["LLAMA_ARG_CACHE_TYPE_K"])
	if !isConflict || argvVal != "q8_0" || envVal != "f16" {
		t.Fatalf("expected preserved conflict for LLAMA_ARG_CACHE_TYPE_K, got %q", merged["LLAMA_ARG_CACHE_TYPE_K"])
	}
	if merged["LLAMA_ARG_N_PARALLEL"] != "4" || merged["LLAMA_ARG_CTX_SIZE"] != "65536" {
		t.Fatalf("non-conflicting values altered: %+v", merged)
	}

	obs := MergeListenerArgvAndEnv(
		[]string{"llama-server", "-ctk", "q8_0"},
		map[string]string{"LLAMA_ARG_CACHE_TYPE_K": "f16"},
	)
	if len(obs.Conflicts) != 1 || obs.Conflicts[0].Key != "LLAMA_ARG_CACHE_TYPE_K" ||
		obs.Conflicts[0].ArgvValue != "q8_0" || obs.Conflicts[0].EnvValue != "f16" {
		t.Fatalf("unexpected conflicts slice: %+v", obs.Conflicts)
	}
}

func TestBindDraftAndTemplateFileDigestsBoundedAndRedacted(t *testing.T) {
	dir := t.TempDir()
	secretTemplate := "SECRET_PRIVATE_CHAT_TEMPLATE_TEXT_NEVER_STORE"
	tplPath := filepath.Join(dir, "private-template.jinja")
	if err := os.WriteFile(tplPath, []byte(secretTemplate), 0o600); err != nil {
		t.Fatal(err)
	}
	tplDigest, err := BindTemplateFileDigest(tplPath)
	if err != nil {
		t.Fatalf("BindTemplateFileDigest: %v", err)
	}
	if tplDigest.Role != "chat_template" || !strings.HasPrefix(tplDigest.SHA256, "sha256:") || tplDigest.ByteLength != int64(len(secretTemplate)) {
		t.Fatalf("unexpected template digest: %+v", tplDigest)
	}
	tplJSON, err := json.Marshal(tplDigest)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tplJSON), secretTemplate) || strings.Contains(string(tplJSON), "private-template") {
		t.Fatalf("template digest leaked content or local path: %s", tplJSON)
	}

	draftPath := filepath.Join(dir, "draft-model.gguf")
	if err := os.WriteFile(draftPath, []byte("GGUF_DRAFT_PAYLOAD_V1"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Exceeding bounded cap fails closed instead of hashing a prefix.
	if _, err := BindDraftFileDigest(draftPath, 8); err == nil {
		t.Fatal("expected bounded cap refusal for oversized draft file")
	}
	// Directory is rejected.
	if _, err := BindTemplateFileDigest(dir); err == nil {
		t.Fatal("expected directory refusal")
	}
	// Symlink is rejected (skip if Windows lacks symlink privilege).
	linkPath := filepath.Join(dir, "link.jinja")
	if err := os.Symlink(tplPath, linkPath); err == nil {
		if _, err := BindTemplateFileDigest(linkPath); err == nil {
			t.Fatal("expected symlink refusal")
		}
	} else if runtime.GOOS != "windows" {
		t.Fatalf("os.Symlink failed on %s: %v", runtime.GOOS, err)
	}

	// Same draft file paired with two different target digests yields distinct PairDigest.
	p1, err := BindSpeculativePair("sha256:target_rev_1", draftPath, "draft-mtp", 1024)
	if err != nil {
		t.Fatalf("BindSpeculativePair 1: %v", err)
	}
	p2, err := BindSpeculativePair("sha256:target_rev_2", draftPath, "draft-mtp", 1024)
	if err != nil {
		t.Fatalf("BindSpeculativePair 2: %v", err)
	}
	if p1.Draft.SHA256 != p2.Draft.SHA256 || p1.PairDigest == p2.PairDigest {
		t.Fatalf("same draft with different target must change PairDigest: p1=%+v p2=%+v", p1, p2)
	}
}
