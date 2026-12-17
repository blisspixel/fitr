package device

import (
	"slices"
	"strings"
	"testing"
)

func TestMoECacheSourcesAndStartBoundaries(t *testing.T) {
	const size = "LLAMA_ARG_MOE_CACHE_MIB"
	const share = "LLAMA_ARG_MOE_CACHE_CPU_SHARE"
	cfg := ParseLlamaServerArgv([]string{"llama-server", "--moe-cache-mib=1024", "--moe-cache-cpu-share", "0.25", "--moe-cache-mib", "2048", "-ncmoe", "3", "-lm", "mmap"}, nil)
	flags := cfg.ConfigMap()
	env := ParseLlamaServerArgv(nil, map[string]string{size: "2048", share: "0.25"})
	if flags[size] != "2048" || flags[share] != "0.25" || env.Options[size].Source != "environment" || env.Options[share].Value != "0.25" {
		t.Fatalf("cache settings were lost: %+v %+v", cfg, env)
	}
	for k, v := range map[string]string{size: "4096", share: "0.5", "LLAMA_ARG_N_CPU_MOE": "1", "LLAMA_ARG_LOAD_MODE": "none"} {
		before := flags[k]
		flags[k] = v
		if !slices.Equal(StartBoundary(cfg.ConfigMap(), flags), []string{k}) {
			t.Errorf("changed %s did not require restart", k)
		}
		flags[k] = before
	}
	conflict := ParseLlamaServerArgv([]string{"llama-server", "--moe-cache-cpu-share=0.25"}, map[string]string{share: "0.75"})
	if s := conflict.Options[share]; s.Source != "argv_env_conflict" || s.EnvValue != "0.75" || s.Value != "0.25" {
		t.Fatalf("conflict lost %+v", s)
	}
	if _, ok := conflict.ConfigMap()[size]; ok {
		t.Fatal("invented a disabled cache")
	}
	for _, v := range []string{"NaN", "Inf", "-1", "1.1", "private-text", "0xff", "1e-999"} {
		value := ParseLlamaServerArgv(nil, map[string]string{share: v}).ConfigMap()[share]
		if !strings.HasPrefix(value, "value_sha256:") {
			t.Errorf("unsafe or invalid share retained for %s", v)
		}
	}
}
