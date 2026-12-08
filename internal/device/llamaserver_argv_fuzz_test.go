package device

import (
	"strings"
	"testing"
)

func FuzzParseLlamaServerArgv(f *testing.F) {
	f.Add("llama-server\x00-c\x0065536\x00-ctk\x00q8_0\x00-fa\x00--spec-type\x00draft-mtp")
	f.Add("llama-server\x00-m\x00/tmp/a.gguf\x00--unknown=1\x00-ctv=q4_0")
	f.Fuzz(func(t *testing.T, raw string) {
		tokens := strings.Split(raw, "\x00")
		cfg := ParseLlamaServerArgv(tokens, map[string]string{"LLAMA_ARG_FIT": "on"})
		if cfg.Parser != LlamaServerParserVersion {
			t.Fatalf("unexpected parser %q", cfg.Parser)
		}
		for _, k := range []string{"LLAMA_ARG_MODEL", "LLAMA_ARG_MODEL_DRAFT", "LLAMA_ARG_CHAT_TEMPLATE_FILE"} {
			if opt, ok := cfg.Options[k]; ok && !strings.HasPrefix(opt.Value, "path_sha256:") {
				t.Fatalf("path option %s not redacted: %q", k, opt.Value)
			}
		}
	})
}
