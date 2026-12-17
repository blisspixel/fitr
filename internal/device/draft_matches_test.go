package device

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestDraftAndTargetKeepFullDistinctCommitments(t *testing.T) {
	for _, opts := range [][]string{{"-m", "/tmp/a", "--spec-draft-model", "/tmp/b"}, {"--model", "/tmp/a", "-md", "/tmp/b"}} {
		cfg := ParseLlamaServerArgv(append([]string{"llama-server"}, opts...), nil)
		for key, path := range map[string]string{"LLAMA_ARG_MODEL": "/tmp/a", "LLAMA_ARG_MODEL_DRAFT": "/tmp/b"} {
			if cfg.Options[key].Value != fmt.Sprintf("path_sha256:%x", sha256.Sum256([]byte(path))) {
				t.Errorf("truncated commitment for %s", key)
			}
		}
	}
}

func TestMatchDraftPathsRequiresBothSources(t *testing.T) {
	args := []string{"llama-server", "-m", "/tmp/target", "-md", "/tmp/draft", "--spec-type", "draft-simple"}
	cfg, src := llamaStartupConfig(ParseLlamaServerArgv(args, nil))
	fp := Fingerprint{ConfigSource: src, Config: cfg}
	if !fp.MatchesDraftPaths("/tmp/target", "/tmp/draft") || fp.SpeculationMode() != "draft-simple" {
		t.Fatal("missing target or draft")
	}
	if fp.MatchesDraftPaths("/tmp/other", "/tmp/draft") || fp.MatchesDraftPaths("/tmp/target", "/tmp/other") {
		t.Fatal("accepted another pair")
	}
	fp.Config, fp.ConfigSource = llamaStartupConfig(ParseLlamaServerArgv(args, map[string]string{"LLAMA_ARG_SPEC_DRAFT_MODEL": "/tmp/another"}))
	if fp.MatchesDraftPaths("/tmp/target", "/tmp/draft") {
		t.Fatal("conflicted draft")
	}
	fp.ConfigSource = ConfigSourceUnobserved
	if fp.SpeculationMode() != "unobserved" || fp.MatchesDraftPaths("/tmp/target", "/tmp/draft") {
		t.Fatal("unobserved launch")
	}
}
