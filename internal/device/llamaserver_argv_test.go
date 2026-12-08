package device

import (
	"strings"
	"testing"
)

func TestParseLlamaServerArgvAndRedactionAndConflict(t *testing.T) {
	argv := []string{
		"/usr/local/bin/llama-server",
		"-m", "/home/alice/models/secret-model.gguf",
		"-c", "655360",
		"-ctk", "q8_0",
		"--cache-type-v=q4_0",
		"-fa",
		"-ub", "2048",
		"-lm", "mmap",
		"--spec-type", "draft-mtp",
		"-md", "/home/alice/models/draft.gguf",
		"--jinja",
		"--unknown-future-flag",
	}
	env := map[string]string{
		"LLAMA_ARG_CACHE_TYPE_K": "f16", // conflicts with argv q8_0
		"LLAMA_ARG_N_PARALLEL":   "4",   // env only
	}
	cfg := ParseLlamaServerArgv(argv, env)
	if cfg.UnrecognizedOptionCount != 1 {
		t.Fatalf("unrecognized count = %d, want 1", cfg.UnrecognizedOptionCount)
	}
	if got := cfg.Options["LLAMA_ARG_CTX_SIZE"]; got.Value != "655360" || got.Source != "argv" {
		t.Fatalf("ctx_size = %+v", got)
	}
	if got := cfg.Options["LLAMA_ARG_CACHE_TYPE_K"]; got.Value != "q8_0" || got.Source != "argv_env_conflict" || got.EnvValue != "f16" {
		t.Fatalf("cache_type_k conflict = %+v", got)
	}
	if got := cfg.Options["LLAMA_ARG_N_PARALLEL"]; got.Value != "4" || got.Source != "environment" {
		t.Fatalf("n_parallel = %+v", got)
	}
	if got := cfg.Options["LLAMA_ARG_FLASH_ATTN"]; got.Value != "on" {
		t.Fatalf("flash_attn = %+v, want on", got)
	}
	if got := cfg.Options["LLAMA_ARG_SPEC_TYPE"]; got.Value != "draft-mtp" {
		t.Fatalf("spec_type = %+v", got)
	}
	for _, key := range []string{"LLAMA_ARG_MODEL", "LLAMA_ARG_MODEL_DRAFT"} {
		val := cfg.Options[key].Value
		if !strings.HasPrefix(val, "path_sha256:") || strings.Contains(val, "alice") {
			t.Fatalf("%s leaked path: %q", key, val)
		}
	}
	// StartBoundary recognizes llama-server config differences and ignores shared absences.
	other := ParseLlamaServerArgv([]string{"llama-server", "-c", "655360", "-ctk", "q4_0"}, nil)
	diff := StartBoundary(cfg.ConfigMap(), other.ConfigMap())
	if len(diff) == 0 {
		t.Fatal("expected StartBoundary difference between q8_0/spec and q4_0")
	}
}

func TestCheckBuildExpectation(t *testing.T) {
	exp := ExpectedBuild{
		Commit:             "94be107",
		SystemInfoContains: []string{"ROCm", "gfx1151"},
		SystemInfoAbsent:   []string{"CPU_ONLY"},
	}
	ok := CheckBuildExpectation(exp, "b12774 (94be107)", "AVX2 = 1 | ROCm = 1 | gfx1151")
	if ok.State != "met" || len(ok.Mismatches) != 0 {
		t.Fatalf("expected met, got %+v", ok)
	}
	miss := CheckBuildExpectation(exp, "b12774 (deadbee)", "AVX2 = 1 | CPU_ONLY")
	if miss.State != "build_expectation_unmet" || len(miss.Mismatches) < 3 {
		t.Fatalf("expected build_expectation_unmet with mismatches, got %+v", miss)
	}
	unobs := CheckBuildExpectation(exp, "", "")
	if unobs.State != "unobserved" {
		t.Fatalf("expected unobserved, got %+v", unobs)
	}
}
