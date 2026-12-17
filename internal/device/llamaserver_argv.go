package device

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

const (
	LlamaServerParserVersion = "llama.cpp-b12774/v4"
	maxLlamaServerArgvTokens = 512
)

// LlamaServerOptionReading is one recognized llama-server start-time option
// extracted from process argv and/or environment. Paths are redacted to a
// SHA-256 digest so local filesystem paths never enter receipts.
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

// Checked against ggml-org/llama.cpp b12774 common/arg.cpp and
// common/speculative.cpp at 171527522610996f5f0acf12334e185156ca8f44.
// Historical canonical keys are preserved even where upstream env names differ.
var llamaServerFlagTable = map[string]llamaOptSpec{
	"-c":                    {canonical: "LLAMA_ARG_CTX_SIZE", envKey: "LLAMA_ARG_CTX_SIZE", effectClass: "window", takesValue: true},
	"--ctx-size":            {canonical: "LLAMA_ARG_CTX_SIZE", envKey: "LLAMA_ARG_CTX_SIZE", effectClass: "window", takesValue: true},
	"-np":                   {canonical: "LLAMA_ARG_N_PARALLEL", envKey: "LLAMA_ARG_N_PARALLEL", effectClass: "window", takesValue: true},
	"--parallel":            {canonical: "LLAMA_ARG_N_PARALLEL", envKey: "LLAMA_ARG_N_PARALLEL", effectClass: "window", takesValue: true},
	"-kvu":                  {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"-no-kvu":               {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"--no-kv-unified":       {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"--kv-unified":          {canonical: "LLAMA_ARG_KV_UNIFIED", envKey: "LLAMA_ARG_KV_UNIFIED", effectClass: "window", takesValue: false},
	"-ctk":                  {canonical: "LLAMA_ARG_CACHE_TYPE_K", envKey: "LLAMA_ARG_CACHE_TYPE_K", effectClass: "memory_quality", takesValue: true},
	"--cache-type-k":        {canonical: "LLAMA_ARG_CACHE_TYPE_K", envKey: "LLAMA_ARG_CACHE_TYPE_K", effectClass: "memory_quality", takesValue: true},
	"-ctv":                  {canonical: "LLAMA_ARG_CACHE_TYPE_V", envKey: "LLAMA_ARG_CACHE_TYPE_V", effectClass: "memory_quality", takesValue: true},
	"--cache-type-v":        {canonical: "LLAMA_ARG_CACHE_TYPE_V", envKey: "LLAMA_ARG_CACHE_TYPE_V", effectClass: "memory_quality", takesValue: true},
	"-fa":                   {canonical: "LLAMA_ARG_FLASH_ATTN", envKey: "LLAMA_ARG_FLASH_ATTN", effectClass: "memory_quality", takesValue: true},
	"--flash-attn":          {canonical: "LLAMA_ARG_FLASH_ATTN", envKey: "LLAMA_ARG_FLASH_ATTN", effectClass: "memory_quality", takesValue: true},
	"--swa-full":            {canonical: "LLAMA_ARG_SWA_FULL", envKey: "LLAMA_ARG_SWA_FULL", effectClass: "memory_quality", takesValue: false},
	"-b":                    {canonical: "LLAMA_ARG_BATCH", envKey: "LLAMA_ARG_BATCH", effectClass: "compute", takesValue: true},
	"--batch-size":          {canonical: "LLAMA_ARG_BATCH", envKey: "LLAMA_ARG_BATCH", effectClass: "compute", takesValue: true},
	"-ub":                   {canonical: "LLAMA_ARG_UBATCH", envKey: "LLAMA_ARG_UBATCH", effectClass: "compute", takesValue: true},
	"--ubatch-size":         {canonical: "LLAMA_ARG_UBATCH", envKey: "LLAMA_ARG_UBATCH", effectClass: "compute", takesValue: true},
	"-lm":                   {canonical: "LLAMA_ARG_LOAD_MODE", envKey: "LLAMA_ARG_LOAD_MODE", effectClass: "placement", takesValue: true},
	"--load-mode":           {canonical: "LLAMA_ARG_LOAD_MODE", envKey: "LLAMA_ARG_LOAD_MODE", effectClass: "placement", takesValue: true},
	"--lazy-mode":           {canonical: "LLAMA_ARG_LAZY_MODE", envKey: "LLAMA_ARG_LAZY_MODE", effectClass: "placement", takesValue: true},
	"-lzm":                  {canonical: "LLAMA_ARG_LAZY_MODE", envKey: "LLAMA_ARG_LAZY_MODE", effectClass: "placement", takesValue: true},
	"-ot":                   {canonical: "LLAMA_ARG_OVERRIDE_TENSOR", envKey: "LLAMA_ARG_OVERRIDE_TENSOR", effectClass: "placement", takesValue: true},
	"--override-tensor":     {canonical: "LLAMA_ARG_OVERRIDE_TENSOR", envKey: "LLAMA_ARG_OVERRIDE_TENSOR", effectClass: "placement", takesValue: true},
	"-cmoe":                 {canonical: "LLAMA_ARG_CPU_MOE", envKey: "LLAMA_ARG_CPU_MOE", effectClass: "placement", takesValue: false},
	"--cpu-moe":             {canonical: "LLAMA_ARG_CPU_MOE", envKey: "LLAMA_ARG_CPU_MOE", effectClass: "placement", takesValue: false},
	"-ncmoe":                {canonical: "LLAMA_ARG_N_CPU_MOE", envKey: "LLAMA_ARG_N_CPU_MOE", effectClass: "placement", takesValue: true},
	"--moe-cache-mib":       {canonical: "LLAMA_ARG_MOE_CACHE_MIB", envKey: "LLAMA_ARG_MOE_CACHE_MIB", effectClass: "placement", takesValue: true},
	"--moe-cache-cpu-share": {canonical: "LLAMA_ARG_MOE_CACHE_CPU_SHARE", envKey: "LLAMA_ARG_MOE_CACHE_CPU_SHARE", effectClass: "placement", takesValue: true},
	"--n-cpu-moe":           {canonical: "LLAMA_ARG_N_CPU_MOE", envKey: "LLAMA_ARG_N_CPU_MOE", effectClass: "placement", takesValue: true},
	"-fit":                  {canonical: "LLAMA_ARG_FIT", envKey: "LLAMA_ARG_FIT", effectClass: "placement", takesValue: true},
	"--fit":                 {canonical: "LLAMA_ARG_FIT", envKey: "LLAMA_ARG_FIT", effectClass: "placement", takesValue: true},
	"--spec-type":           {canonical: "LLAMA_ARG_SPEC_TYPE", envKey: "LLAMA_ARG_SPEC_TYPE", effectClass: "speculative", takesValue: true},
	"-md":                   {canonical: "LLAMA_ARG_MODEL_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_MODEL", effectClass: "speculative", takesValue: true, isPath: true},
	"--spec-draft-model":    {canonical: "LLAMA_ARG_MODEL_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_MODEL", effectClass: "speculative", takesValue: true, isPath: true},
	"--model-draft":         {canonical: "LLAMA_ARG_MODEL_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_MODEL", effectClass: "speculative", takesValue: true, isPath: true},
	"-ngld":                 {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--n-gpu-layers-draft":  {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--spec-draft-ngl":      {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--gpu-layers-draft":    {canonical: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", envKey: "LLAMA_ARG_N_GPU_LAYERS_DRAFT", effectClass: "speculative", takesValue: true},
	"--cache-type-k-draft":  {canonical: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_K", effectClass: "speculative", takesValue: true},
	"-ctkd":                 {canonical: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_K", effectClass: "speculative", takesValue: true},
	"--spec-draft-type-k":   {canonical: "LLAMA_ARG_CACHE_TYPE_K_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_K", effectClass: "speculative", takesValue: true},
	"--cache-type-v-draft":  {canonical: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_V", effectClass: "speculative", takesValue: true},
	"-ctvd":                 {canonical: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_V", effectClass: "speculative", takesValue: true},
	"--spec-draft-type-v":   {canonical: "LLAMA_ARG_CACHE_TYPE_V_DRAFT", envKey: "LLAMA_ARG_SPEC_DRAFT_CACHE_TYPE_V", effectClass: "speculative", takesValue: true},
	"--jinja":               {canonical: "LLAMA_ARG_JINJA", envKey: "LLAMA_ARG_JINJA", effectClass: "template", takesValue: false},
	"--no-jinja":            {canonical: "LLAMA_ARG_JINJA", envKey: "LLAMA_ARG_JINJA", effectClass: "template", takesValue: false},
	"--chat-template":       {canonical: "LLAMA_ARG_CHAT_TEMPLATE", envKey: "LLAMA_ARG_CHAT_TEMPLATE", effectClass: "template", takesValue: true},
	"--chat-template-file":  {canonical: "LLAMA_ARG_CHAT_TEMPLATE_FILE", envKey: "LLAMA_ARG_CHAT_TEMPLATE_FILE", effectClass: "template", takesValue: true, isPath: true},
	"--reasoning-format":    {canonical: "LLAMA_ARG_REASONING_FORMAT", envKey: "LLAMA_ARG_THINK", effectClass: "template", takesValue: true},
	"--reasoning-budget":    {canonical: "LLAMA_ARG_REASONING_BUDGET", envKey: "LLAMA_ARG_THINK_BUDGET", effectClass: "template", takesValue: true},
	"-m":                    {canonical: "LLAMA_ARG_MODEL", envKey: "LLAMA_ARG_MODEL", effectClass: "identity", takesValue: true, isPath: true},
	"--model":               {canonical: "LLAMA_ARG_MODEL", envKey: "LLAMA_ARG_MODEL", effectClass: "identity", takesValue: true, isPath: true},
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
	parseLlamaTokensInto(&cfg, argv)
	parseLlamaEnvInto(&cfg, env)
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
		if opt.Source == "argv_env_conflict" {
			out[k] = FormatArgvEnvConflict(opt.Value, opt.EnvValue)
		}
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
		clean := sanitizeLlamaOptionValue(val, spec)
		if arg, present := cfg.Options[spec.canonical]; present {
			if arg.Value != clean {
				arg.Source = "argv_env_conflict"
				arg.EnvValue = clean
				cfg.Options[spec.canonical] = arg
			}
			continue
		}
		cfg.Options[spec.canonical] = LlamaServerOptionReading{
			CanonicalKey: spec.canonical,
			EffectClass:  spec.effectClass,
			Value:        clean,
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
		if tok == "--" {
			break
		}
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			continue
		}
		flagName, inlineVal, hasInline := strings.Cut(tok, "=")
		spec, ok := llamaServerFlagTable[flagName]
		if !ok {
			cfg.UnrecognizedOptionCount++
			continue
		}
		val, advance, okVal := resolveLlamaTokenValue(flagName, inlineVal, hasInline, spec, tokens, i)
		if !okVal || val == "" {
			cfg.UnrecognizedOptionCount++
			continue
		}
		i += advance
		recordLlamaArgvOption(cfg, spec, sanitizeLlamaOptionValue(val, spec))
	}
}

func resolveLlamaTokenValue(flagName, inlineVal string, hasInline bool, spec llamaOptSpec, tokens []string, idx int) (string, int, bool) {
	if flagName == "--no-jinja" || flagName == "--no-kv-unified" || flagName == "-no-kvu" {
		return "false", 0, !hasInline
	}
	if !spec.takesValue {
		if hasInline {
			return inlineVal, 0, true
		}
		return "true", 0, true
	}
	if hasInline {
		return inlineVal, 0, true
	}
	if idx+1 < len(tokens) && tokens[idx+1] == "-1" && (spec.canonical == "LLAMA_ARG_REASONING_BUDGET" || spec.canonical == "LLAMA_ARG_N_PARALLEL") {
		return "-1", 1, true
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
	if prev, ok := cfg.Options[spec.canonical]; ok && spec.canonical == "LLAMA_ARG_SPEC_TYPE" {
		// common/arg.cpp appends --spec-type occurrences in argument order.
		val = prev.Value + "," + val
	}
	cfg.Options[spec.canonical] = LlamaServerOptionReading{CanonicalKey: spec.canonical, EffectClass: spec.effectClass, Value: val, Source: "argv"}
}

// Never copy arbitrary launch text into a fingerprint. Keep an opaque
// equality boundary for templates, tensor expressions and unknown values.
func sanitizeLlamaOptionValue(raw string, spec llamaOptSpec) string {
	if spec.isPath {
		return launchPathDigest(raw)
	}
	switch spec.canonical {
	case "LLAMA_ARG_MOE_CACHE_CPU_SHARE":
		// Only expose a bounded decimal in [0,1]. Other spellings keep
		// a digest boundary and cannot become a measured fraction.
		if len(raw) <= 16 && strings.Trim(raw, "0123456789.") == "" {
			if n, err := strconv.ParseFloat(raw, 64); err == nil && n >= 0 && n <= 1 {
				return raw
			}
		}
	case "LLAMA_ARG_MOE_CACHE_MIB":
		if n, err := strconv.ParseUint(raw, 10, 31); err == nil && strconv.FormatUint(n, 10) == raw {
			return raw
		}
	case "LLAMA_ARG_SPEC_TYPE":
		if ValidSpecTypes(raw) {
			return raw
		}
	case "LLAMA_ARG_CHAT_TEMPLATE", "LLAMA_ARG_OVERRIDE_TENSOR":
	// Always digest free-form values.
	default:
		if n, err := strconv.ParseInt(raw, 10, 32); err == nil && strconv.FormatInt(n, 10) == raw {
			return raw
		}
		switch raw {
		case "true", "false", "on", "off", "auto", "none", "all", "mmap", "mlock", "mmap+mlock", "dio", "deepseek", "deepseek-legacy",
			"f32", "f16", "bf16", "f8_e4m3", "q8_0", "q4_0", "q4_1", "iq4_nl", "q5_0", "q5_1":
			return raw
		}
	}
	sum := sha256.Sum256([]byte(raw))
	return "value_sha256:" + hex.EncodeToString(sum[:])
}

// ValidSpecTypes recognizes modes that can appear in listener observations.
func ValidSpecTypes(raw string) bool {
	for mode := range strings.SplitSeq(raw, ",") {
		switch mode {
		case "none", "draft-simple", "draft-eagle3", "draft-mtp", "draft-dflash", "draft-dspark", "draft-dflash2", "draft-lilicorr",
			"ngram-simple", "ngram-map-k", "ngram-map-k4v", "ngram-mod", "ngram-cache":
		default:
			return false
		}
	}
	return raw != ""
}

// ExpectedBuild declares operator-expected runtime build metadata checked
// against llama-server /props build_info and system_info (#149).
type ExpectedBuild struct {
	Commit             string   `json:"commit,omitempty"`
	SystemInfoContains []string `json:"system_info_contains,omitempty"`
	SystemInfoAbsent   []string `json:"system_info_absent,omitempty"`
}

// Meaningful refuses empty declarations and conditions that would be
// silently skipped when checking the server's reported build features.
func (e ExpectedBuild) Meaningful() bool {
	if e.Commit != "" && strings.TrimSpace(e.Commit) == "" {
		return false
	}
	for _, features := range [][]string{e.SystemInfoContains, e.SystemInfoAbsent} {
		for _, feature := range features {
			if strings.TrimSpace(feature) == "" {
				return false
			}
		}
	}
	return e.Commit != "" || len(e.SystemInfoContains)+len(e.SystemInfoAbsent) > 0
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
	if (strings.TrimSpace(expected.Commit) != "" && strings.TrimSpace(buildInfo) == "") ||
		((len(expected.SystemInfoAbsent) > 0 || len(expected.SystemInfoContains) > 0) && strings.TrimSpace(systemInfo) == "") {
		return BuildExpectationResult{
			State:      "unobserved",
			Mismatches: []string{"required build_info or system_info was not reported"},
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

const ConfigSourceLlamaStartup = "listener-startup"

// Only typed, redacted fields cross into the fingerprint. Record the
// parser and provenance of each setting. Unknown option text stays local.
func llamaStartupConfig(launch LlamaServerLaunchConfig) (map[string]string, string) {
	if launch.Truncated || len(launch.Options) == 0 {
		return map[string]string{}, ConfigSourceUnobserved
	}
	config := launch.ConfigMap()
	config["FITR_LLAMA_PARSER"] = launch.Parser
	if launch.UnrecognizedOptionCount > 0 {
		config["FITR_LLAMA_UNKNOWN_COUNT"] = strconv.Itoa(launch.UnrecognizedOptionCount)
	}
	for key, option := range launch.Options {
		config["FITR_SOURCE_"+key] = option.Source
	}
	return config, ConfigSourceLlamaStartup
}

// SpeculationNote never interprets a launch request as a measured draft
// acceptance count. Avoid rendering arbitrary input from imported records.
func (f Fingerprint) SpeculationNote() string {
	if f.ConfigSource != ConfigSourceLlamaStartup {
		return ""
	}
	mode := f.Config["LLAMA_ARG_SPEC_TYPE"]
	if mode == "" && f.Config["LLAMA_ARG_MODEL_DRAFT"] == "" {
		return ""
	}
	if !ValidSpecTypes(mode) {
		mode = "unresolved"
	}
	return "speculative decoding setting " + mode + ". Draft acceptance unobserved."
}

func launchPathDigest(path string) string {
	sum := sha256.Sum256([]byte(path))
	return "path_sha256:" + hex.EncodeToString(sum[:])
}

// MatchesDraftPaths uses only operator-supplied paths. Never open paths
// suggested by the listener, including paths from its environment.
func (f Fingerprint) MatchesDraftPaths(target, draft string) bool {
	if f.ConfigSource != ConfigSourceLlamaStartup || f.Config["FITR_LLAMA_PARSER"] != LlamaServerParserVersion || target == "" || draft == "" || target == draft {
		return false
	}
	for key, path := range map[string]string{"LLAMA_ARG_MODEL": target, "LLAMA_ARG_MODEL_DRAFT": draft} {
		source := f.Config["FITR_SOURCE_"+key]
		if (source != "argv" && source != "environment") || f.Config[key] != launchPathDigest(path) {
			return false
		}
	}
	return true
}

// SpeculationMode never exposes unknown raw launch arguments.
func (f Fingerprint) SpeculationMode() string {
	mode := f.Config["LLAMA_ARG_SPEC_TYPE"]
	if f.ConfigSource != ConfigSourceLlamaStartup || !ValidSpecTypes(mode) {
		return "unobserved"
	}
	return mode
}
