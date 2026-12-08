package device

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

const (
	LlamaServerParserVersion = "llama.cpp-b12774/v1"
	maxLlamaServerArgvTokens = 512
)

// LlamaServerOptionReading is one recognized llama-server start-time option
// extracted from process argv and/or environment. Paths are redacted to a
// SHA-256 digest prefix so local filesystem paths never enter receipts.
type LlamaServerOptionReading struct {
	CanonicalKey string `json:"canonical_key"`
	EffectClass  string `json:"effect_class"`
	Value        string `json:"value"`
	Source       string `json:"source"` // "argv" | "environment" | "argv_env_conflict"
	EnvValue     string `json:"env_value,omitempty"`
}

// LlamaServerLaunchConfig is the redacted start-time configuration read from a
// local llama-server listener's argv and environment.
type LlamaServerLaunchConfig struct {
	Parser                  string                              `json:"parser"`
	Options                 map[string]LlamaServerOptionReading `json:"options,omitempty"`
	UnrecognizedOptionCount int                                 `json:"unrecognized_option_count,omitempty"`
	Truncated               bool                                `json:"truncated,omitempty"`
}

type llamaOptSpec struct {
	canonical   string
	envKey      string
	effectClass string
	takesValue  bool
	isPath      bool
}

// Versioned against llama.cpp b12774 (common/arg.cpp).
var llamaServerFlagTable = map[string]llamaOptSpec{
	"-c":                   {canonical: "LLAMA_ARG_CTX_SIZE", envKey: "LLAMA_ARG_CTX_SIZE", effectClass: "window", takesValue: true},
	"--ctx-size":           {canonical: "LLAMA_ARG_CTX_SIZE", envKey: "LLAMA_ARG_CTX_SIZE", effectClass: "window", takesValue: true},
	"-np":                  {canonical: "LLAMA_ARG_N_PARALLEL", envKey: "LLAMA_ARG_N_PARALLEL", effectClass: "window", takesValue: true},
	"--parallel":           {canonical: "LLAMA_ARG_N_PARALLEL", envKey: "LLAMA_ARG_N_PARALLEL", effectClass: "window", takesValue: true},
	"-kvu":                 {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"--kv-unified":         {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"-ctk":                 {canonical: "LLAMA_ARG_CACHE_TYPE_K", envKey: "LLAMA_ARG_CACHE_TYPE_K", effectClass: "memory_quality", takesValue: true},
	"--cache-type-k":       {canonical: "LLAMA_ARG_CACHE_TYPE_K", envKey: "LLAMA_ARG_CACHE_TYPE_K", effectClass: "memory_quality", takesValue: true},
	"-ctv":                 {canonical: "LLAMA_ARG_CACHE_TYPE_V", envKey: "LLAMA_ARG_CACHE_TYPE_V", effectClass: "memory_quality", takesValue: true},
	"--cache-type-v":       {canonical: "LLAMA_ARG_CACHE_TYPE_V", envKey: "LLAMA_ARG_CACHE_TYPE_V", effectClass: "memory_quality", takesValue: true},
	"-fa":                  {canonical: "LLAMA_ARG_FLASH_ATTN", envKey: "LLAMA_ARG_FLASH_ATTN", effectClass: "memory_quality", takesValue: true},
	"--flash-attn":         {canonical: "LLAMA_ARG_FLASH_ATTN", envKey: "LLAMA_ARG_FLASH_ATTN", effectClass: "memory_quality", takesValue: true},
	"--swa-full":           {canonical: "LLAMA_ARG_SWA_FULL", envKey: "LLAMA_ARG_SWA_FULL", effectClass: "memory_quality", takesValue: false},
	"-b":                   {canonical: "LLAMA_ARG_BATCH", envKey: "LLAMA_ARG_BATCH", effectClass: "compute", takesValue: true},
	"--batch-size":         {canonical: "LLAMA_ARG_BATCH", envKey: "LLAMA_ARG_BATCH", effectClass: "compute", takesValue: true},
	"-ub":                  {canonical: "LLAMA_ARG_UBATCH", envKey: "LLAMA_ARG_UBATCH", effectClass: "compute", takesValue: true},
	"--ubatch-size":        {canonical: "LLAMA_ARG_UBATCH", envKey: "LLAMA_ARG_UBATCH", effectClass: "compute", takesValue: true},
	"-lm":                  {canonical: "LLAMA_ARG_LOAD_MODE", envKey: "LLAMA_ARG_LOAD_MODE", effectClass: "placement", takesValue: true},
	"--load-mode":          {canonical: "LLAMA_ARG_LOAD_MODE", envKey: "LLAMA_ARG_LOAD_MODE", effectClass: "placement", takesValue: true},
	"--mlock":              {canonical: "LLAMA_ARG_MLOCK", envKey: "LLAMA_ARG_MLOCK", effectClass: "placement", takesValue: false},
	"-ot":                  {canonical: "LLAMA_ARG_OVERRIDE_TENSOR", envKey: "LLAMA_ARG_OVERRIDE_TENSOR", effectClass: "placement", takesValue: true},
	"--override-tensor":    {canonical: "LLAMA_ARG_OVERRIDE_TENSOR", envKey: "LLAMA_ARG_OVERRIDE_TENSOR", effectClass: "placement", takesValue: true},
	"-cmoe":                {canonical: "LLAMA_ARG_CPU_MOE", envKey: "LLAMA_ARG_CPU_MOE", effectClass: "placement", takesValue: false},
	"--cpu-moe":            {canonical: "LLAMA_ARG_CPU_MOE", envKey: "LLAMA_ARG_CPU_MOE", effectClass: "placement", takesValue: false},
	"-ncmoe":               {canonical: "LLAMA_ARG_N_CPU_MOE", envKey: "LLAMA_ARG_N_CPU_MOE", effectClass: "placement", takesValue: true},
	"--n-cpu-moe":          {canonical: "LLAMA_ARG_N_CPU_MOE", envKey: "LLAMA_ARG_N_CPU_MOE", effectClass: "placement", takesValue: true},
	"-fit":                 {canonical: "LLAMA_ARG_FIT", envKey: "LLAMA_ARG_FIT", effectClass: "placement", takesValue: true},
	"--fit":                {canonical: "LLAMA_ARG_FIT", envKey: "LLAMA_ARG_FIT", effectClass: "placement", takesValue: true},
	"--spec-type":          {canonical: "LLAMA_ARG_SPEC_TYPE", envKey: "LLAMA_ARG_SPEC_TYPE", effectClass: "speculative", takesValue: true},
	"-md":                  {canonical: "LLAMA_ARG_MODEL_DRAFT", envKey: "LLAMA_ARG_MODEL_DRAFT", effectClass: "speculative", takesValue: true, isPath: true},
	"--model-draft":        {canonical: "LLAMA_ARG_MODEL_DRAFT", envKey: "LLAMA_ARG_MODEL_DRAFT", effectClass: "speculative", takesValue: true, isPath: true},
	"-ngld":                {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--gpu-layers-draft":   {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--cache-type-k-draft": {canonical: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", envKey: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", effectClass: "speculative", takesValue: true},
	"--cache-type-v-draft": {canonical: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", envKey: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", effectClass: "speculative", takesValue: true},
	"--jinja":              {canonical: "LLAMA_ARG_JINJA", envKey: "LLAMA_ARG_JINJA", effectClass: "template", takesValue: false},
	"--chat-template":      {canonical: "LLAMA_ARG_CHAT_TEMPLATE", envKey: "LLAMA_ARG_CHAT_TEMPLATE", effectClass: "template", takesValue: true},
	"--chat-template-file": {canonical: "LLAMA_ARG_CHAT_TEMPLATE_FILE", envKey: "LLAMA_ARG_CHAT_TEMPLATE_FILE", effectClass: "template", takesValue: true, isPath: true},
	"--reasoning-format":   {canonical: "LLAMA_ARG_REASONING_FORMAT", envKey: "LLAMA_ARG_REASONING_FORMAT", effectClass: "template", takesValue: true},
	"--reasoning-budget":   {canonical: "LLAMA_ARG_REASONING_BUDGET", envKey: "LLAMA_ARG_REASONING_BUDGET", effectClass: "template", takesValue: true},
	"-m":                   {canonical: "LLAMA_ARG_MODEL", envKey: "LLAMA_ARG_MODEL", effectClass: "identity", takesValue: true, isPath: true},
	"--model":              {canonical: "LLAMA_ARG_MODEL", envKey: "LLAMA_ARG_MODEL", effectClass: "identity", takesValue: true, isPath: true},
}

// ParseLlamaServerArgv parses a bounded llama-server argv vector and optional
// environment map into canonical start-time option readings. Absent options
// stay absent (never defaulted); local file paths are replaced by SHA-256
// path digests; argv/env disagreements are preserved explicitly.
func ParseLlamaServerArgv(argv []string, env map[string]string) LlamaServerLaunchConfig {
	cfg := LlamaServerLaunchConfig{
		Parser:  LlamaServerParserVersion,
		Options: map[string]LlamaServerOptionReading{},
	}
	parseLlamaEnvInto(&cfg, env)
	parseLlamaTokensInto(&cfg, argv)
	if len(cfg.Options) == 0 {
		cfg.Options = nil
	}
	return cfg
}

// ConfigMap projects recognized start-time options into the canonical
// key->value map used by StartBoundary and Fingerprint.Config.
func (c LlamaServerLaunchConfig) ConfigMap() map[string]string {
	if len(c.Options) == 0 {
		return nil
	}
	out := make(map[string]string, len(c.Options))
	for k, opt := range c.Options {
		out[k] = opt.Value
	}
	return out
}

func parseLlamaEnvInto(cfg *LlamaServerLaunchConfig, env map[string]string) {
	if len(env) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, spec := range llamaServerFlagTable {
		if seen[spec.envKey] {
			continue
		}
		seen[spec.envKey] = true
		val, ok := env[spec.envKey]
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		cfg.Options[spec.canonical] = LlamaServerOptionReading{
			CanonicalKey: spec.canonical,
			EffectClass:  spec.effectClass,
			Value:        sanitizeLlamaOptionValue(val, spec.isPath),
			Source:       "environment",
		}
	}
}

func parseLlamaTokensInto(cfg *LlamaServerLaunchConfig, argv []string) {
	if len(argv) <= 1 {
		return
	}
	tokens := argv[1:]
	if len(tokens) > maxLlamaServerArgvTokens {
		tokens = tokens[:maxLlamaServerArgvTokens]
		cfg.Truncated = true
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" || tok == "--" {
			continue
		}
		flagName, inlineVal, hasInline := strings.Cut(tok, "=")
		spec, ok := llamaServerFlagTable[flagName]
		if !ok {
			cfg.UnrecognizedOptionCount++
			continue
		}
		val, advance, okVal := resolveLlamaTokenValue(flagName, inlineVal, hasInline, spec, tokens, i)
		if !okVal {
			cfg.UnrecognizedOptionCount++
			continue
		}
		i += advance
		recordLlamaArgvOption(cfg, spec, sanitizeLlamaOptionValue(val, spec.isPath))
	}
}

func resolveLlamaTokenValue(flagName, inlineVal string, hasInline bool, spec llamaOptSpec, tokens []string, idx int) (string, int, bool) {
	if !spec.takesValue {
		if hasInline {
			return inlineVal, 0, true
		}
		return "true", 0, true
	}
	if hasInline {
		return inlineVal, 0, true
	}
	if idx+1 < len(tokens) && !strings.HasPrefix(tokens[idx+1], "-") {
		return tokens[idx+1], 1, true
	}
	if flagName == "-fa" || flagName == "--flash-attn" {
		return "on", 0, true
	}
	return "", 0, false
}

func recordLlamaArgvOption(cfg *LlamaServerLaunchConfig, spec llamaOptSpec, val string) {
	existing, hadEnv := cfg.Options[spec.canonical]
	if hadEnv && existing.Source == "environment" && existing.Value != val {
		cfg.Options[spec.canonical] = LlamaServerOptionReading{
			CanonicalKey: spec.canonical,
			EffectClass:  spec.effectClass,
			Value:        val,
			Source:       "argv_env_conflict",
			EnvValue:     existing.Value,
		}
		return
	}
	cfg.Options[spec.canonical] = LlamaServerOptionReading{
		CanonicalKey: spec.canonical,
		EffectClass:  spec.effectClass,
		Value:        val,
		Source:       "argv",
	}
}

func sanitizeLlamaOptionValue(raw string, isPath bool) string {
	trimmed := strings.TrimSpace(raw)
	if isPath {
		sum := sha256.Sum256([]byte(trimmed))
		return "path_sha256:" + hex.EncodeToString(sum[:8])
	}
	if len(trimmed) > 128 {
		trimmed = trimmed[:128]
	}
	return trimmed
}

// ExpectedBuild declares operator-expected runtime build metadata checked
// against llama-server /props build_info and system_info (#149).
type ExpectedBuild struct {
	Commit             string   `json:"commit,omitempty"`
	SystemInfoContains []string `json:"system_info_contains,omitempty"`
	SystemInfoAbsent   []string `json:"system_info_absent,omitempty"`
}

// BuildExpectationResult reports whether runtime build metadata matched the
// operator's declared ExpectedBuild.
type BuildExpectationResult struct {
	State      string   `json:"state"` // "met" | "build_expectation_unmet" | "unobserved"
	Mismatches []string `json:"mismatches,omitempty"`
}

func CheckBuildExpectation(expected ExpectedBuild, buildInfo, systemInfo string) BuildExpectationResult {
	if expected.Commit == "" && len(expected.SystemInfoContains) == 0 && len(expected.SystemInfoAbsent) == 0 {
		return BuildExpectationResult{State: "met"}
	}
	if strings.TrimSpace(buildInfo) == "" && strings.TrimSpace(systemInfo) == "" {
		return BuildExpectationResult{
			State:      "unobserved",
			Mismatches: []string{"runtime build_info and system_info were not reported"},
		}
	}
	var mismatches []string
	if c := strings.TrimSpace(expected.Commit); c != "" && !strings.Contains(strings.ToLower(buildInfo), strings.ToLower(c)) {
		mismatches = append(mismatches, "build_info missing expected commit "+c)
	}
	for _, want := range expected.SystemInfoContains {
		w := strings.TrimSpace(want)
		if w != "" && !strings.Contains(systemInfo, w) {
			mismatches = append(mismatches, "system_info missing "+w)
		}
	}
	for _, forbid := range expected.SystemInfoAbsent {
		f := strings.TrimSpace(forbid)
		if f != "" && strings.Contains(systemInfo, f) {
			mismatches = append(mismatches, "system_info unexpectedly contains "+f)
		}
	}
	sort.Strings(mismatches)
	if len(mismatches) > 0 {
		return BuildExpectationResult{State: "build_expectation_unmet", Mismatches: mismatches}
	}
	return BuildExpectationResult{State: "met"}
}
