package device

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestListenerLaunchRedactsNonOptionDataAndIdentifiesConflicts(t *testing.T) {
	env := map[string]string{"LLAMA_ARG_CACHE_TYPE_K": "f16", "LLAMA_ARG_SPEC_DRAFT_MODEL": "/private/a", "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_K": "q8_0", "LLAMA_ARG_THINK": "deepseek"}
	argv := []string{"llama-server", "--spec-draft-model=/private/b", "-ctkd", "q4_0", "--cache-type-k", "f16", "-ctk", "q8_0", "--spec-type", "draft-mtp", "--spec-type=ngram-mod", "--chat-template", "private content", "--override-tensor", "private=CPU", "--parallel", "/private/arg", "--no-jinja"}
	cfg := ParseLlamaServerArgv(argv, env)
	body, err := json.Marshal(cfg)
	if err != nil || strings.Contains(string(body), "private") {
		t.Error("private option value returned")
	}
	for _, key := range []string{"LLAMA_ARG_MODEL_DRAFT", "LLAMA_ARG_CACHE_TYPE_K", "LLAMA_ARG_CACHE_TYPE_K_DRAFT"} {
		if cfg.Options[key].Source != "argv_env_conflict" {
			t.Errorf("lost %s disagreement", key)
		}
	}
	if got := cfg.Options["LLAMA_ARG_SPEC_TYPE"].Value; got != "draft-mtp,ngram-mod" {
		t.Errorf("lost one speculative type: %q", got)
	}
	if cfg.Options["LLAMA_ARG_JINJA"].Value != "false" || cfg.Options["LLAMA_ARG_REASONING_FORMAT"].Value != "deepseek" {
		t.Error("lost negation or reasoning format")
	}
	if cfg.ConfigMap()["LLAMA_ARG_CACHE_TYPE_K"] == "q8_0" {
		t.Error("config map lost conflict")
	}
}

func TestUnknownOptionCannotManufacturePathInReceipt(t *testing.T) {
	cfg := ParseLlamaServerArgv([]string{"llama-server", "--spec-type=private/path", "--chat-template", "private", "--cache-type-k=private"}, nil)
	b, err := json.Marshal(cfg)
	if err != nil || strings.Contains(string(b), "private") {
		t.Fatal("unrecognized data leaked")
	}
}

func TestLaunchProvenanceChangesConfigurationWithoutExposingSecrets(t *testing.T) {
	var keys []string
	var configs []map[string]string
	for _, dtype := range []string{"q8_0", "q4_0"} {
		launch := ParseLlamaServerArgv([]string{"llama-server", "-ctk", dtype, "--spec-type", "draft-mtp", "--unknown=private", "--chat-template", "private"}, map[string]string{"PRIVATE_KEY": "private"})
		cfg, source := llamaStartupConfig(launch)
		if source != ConfigSourceLlamaStartup || cfg["FITR_LLAMA_UNKNOWN_COUNT"] != "1" || cfg["FITR_SOURCE_LLAMA_ARG_CACHE_TYPE_K"] != "argv" {
			t.Fatal(cfg)
		}
		raw, err := json.Marshal(cfg)
		if err != nil || strings.Contains(string(raw), "private") {
			t.Fatal("private launch text in fingerprint")
		}
		fp := validFingerprint()
		fp.Config, fp.ConfigSource = cfg, source
		if note := fp.SpeculationNote(); !strings.Contains(note, "draft-mtp") || !strings.Contains(note, "acceptance unobserved") {
			t.Fatal(note)
		}
		v2, err := NewFingerprintV2(fp, verifiedContext(8192, 8192))
		if err != nil {
			t.Fatal(err)
		}
		key, err := v2.ComparabilityKey()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
		configs = append(configs, cfg)
		launch.Truncated = true
		if _, src := llamaStartupConfig(launch); src != ConfigSourceUnobserved {
			t.Error("truncated argv promoted")
		}
	}
	if keys[0] == keys[1] || len(StartBoundary(configs[0], configs[1])) != 1 {
		t.Fatal("cache types pooled")
	}
}

func TestLazyModeHasSeparateStartBoundary(t *testing.T) {
	on := ParseLlamaServerArgv([]string{"llama-server", "--load-mode=mmap", "-lzm", "on"}, nil)
	off := ParseLlamaServerArgv([]string{"llama-server", "-lm", "mmap", "--lazy-mode=off"}, map[string]string{"LLAMA_ARG_LAZY_MODE": "auto"})
	boundary := StartBoundary(on.ConfigMap(), off.ConfigMap())
	if len(boundary) != 1 || boundary[0] != "LLAMA_ARG_LAZY_MODE" || off.Options[boundary[0]].Source != "argv_env_conflict" {
		t.Fatal(boundary)
	}
}
