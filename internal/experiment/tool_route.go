package experiment

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	// ToolRoutePlanSchema versions the sealed paired route-comparison plan.
	ToolRoutePlanSchema = "fitr.experiment.tool-route.plan.v1"
	// ToolRouteReportSchema versions the derived paired route-comparison report.
	ToolRouteReportSchema = "fitr.experiment.tool-route.report.v1"

	ToolRouteKindPaired    = "paired"
	ToolRouteKindAAControl = "aa_control"

	ToolRouteOrderAB = "ab"
	ToolRouteOrderBA = "ba"
	ToolRouteOrderAA = "aa"

	ToolRouteArmA       = "arm_a"
	ToolRouteArmB       = "arm_b"
	ToolRouteArmARepeat = "arm_a_repeat"

	ToolRouteOutcomePass         = "pass"
	ToolRouteOutcomeFail         = "fail"
	ToolRouteOutcomeRouteFault   = "route_fault"
	ToolRouteOutcomeSkippedFault = "skipped_after_fault"
	ToolRouteOutcomeUnsupported  = "capability_unsupported"

	ToolRouteFaultHTTP            = "http_error"
	ToolRouteFaultTimeout         = "timeout"
	ToolRouteFaultStreamMalformed = "stream_malformed"
	ToolRouteFaultStreamTruncated = "stream_truncated"
	ToolRouteFaultStreamProtocol  = "stream_protocol"
	ToolRouteFaultTransport       = "transport_error"

	ToolRouteStatusPlanned          = "planned"
	ToolRouteStatusAgreed           = "agreed"
	ToolRouteStatusDiverged         = "diverged"
	ToolRouteStatusFamilyFinding    = "family_finding"
	ToolRouteStatusRouteFault       = "route_fault"
	ToolRouteStatusInconclusive     = "inconclusive"
	ToolRouteStatusRouteUnsupported = "route_unsupported"

	ToolRouteDecisionPlanned      = "planned"
	ToolRouteDecisionGo           = "go"
	ToolRouteDecisionNoGo         = "no_go"
	ToolRouteDecisionInconclusive = "inconclusive"
	ToolRouteDecisionUnsupported  = "unsupported"

	ToolRouteArmBModeOAIStream    = "oai-stream"
	ToolRouteArmBModeNativeStream = "native-stream"
	ToolRouteArmBModeOAINonStream = "oai-nonstream"

	DefaultToolRouteInstancesPerFamily = 4
	DefaultToolRouteAAControlPairs     = 12
	DefaultToolRouteMcNemarAlpha       = 0.0125
	DefaultToolRouteMinDiscordantFams  = 3
	DefaultToolRouteNumPredict         = 512
	MaxToolRouteInstancesPerFamily     = 16
	MaxToolRouteAAControlPairs         = 24
	maxToolRoutePairs                  = 256
	maxToolRouteReportBytes            = 2 << 20

	toolRouteRestartAdvisory = "target runtime was not restarted by fitr; if a streamed route hung or faulted on your own server, inspect its logs and restart it manually before further measurements"
	toolRouteScopeLimit      = "Paired single-turn tool-channel verdict check bound to one runtime build and sealed route pair; streamed timing is client-derived and excluded from speed comparisons; Ollama /v1/chat/completions omits top_k and repeat_penalty, so an Ollama divergence requires a non-streamed /v1/chat/completions path-isolation arm before attributing the flip to streaming; no prompts, tool names, local paths, or raw model outputs are retained."
)

// ToolRouteIdentity seals the exact wire route and declared request controls
// exercised by one arm.
type ToolRouteIdentity struct {
	Name              string `json:"name"`
	Path              string `json:"path"`
	Stream            bool   `json:"stream"`
	ToolChoice        string `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool  `json:"parallel_tool_calls,omitempty"`
	ReasoningField    string `json:"reasoning_field,omitempty"`
	SamplerExtensions bool   `json:"sampler_extensions,omitempty"`
}

// ToolRoutePairPlan seals one paired or A/A control prompt instance and its
// counterbalanced execution order before any request is dispatched.
type ToolRoutePairPlan struct {
	PairID       string `json:"pair_id"`
	Kind         string `json:"kind"`
	Family       string `json:"family"`
	Need         string `json:"need"`
	Instance     int    `json:"instance"`
	Seed         uint64 `json:"seed"`
	PromptSHA256 string `json:"prompt_sha256"`
	Order        string `json:"order"`
}

// ToolRoutePlanSpec collects the caller inputs for sealing a tool-route plan.
type ToolRoutePlanSpec struct {
	Model                 string
	Backend               string
	RuntimeBuild          string
	ArtifactDigest        string
	Context               int
	NumPredict            int
	Sampling              PromptRenderSampling
	ArmA                  ToolRouteIdentity
	ArmB                  ToolRouteIdentity
	Catalog               *ToolCatalogSummary
	Families              []string
	InstancesPerFamily    int
	AAControlPairs        int
	McNemarAlpha          float64
	MinDiscordantFamilies int
	Seed                  uint64
	VerifierDigest        string
	Pairs                 []ToolRoutePairPlan
}

// ToolRoutePlan is the pre-inference sealed plan for paired route verification.
type ToolRoutePlan struct {
	Schema                string               `json:"schema"`
	PlanSHA256            string               `json:"plan_sha256"`
	ExploratoryOnly       bool                 `json:"exploratory_only"`
	Model                 string               `json:"model"`
	Backend               string               `json:"backend"`
	RuntimeBuild          string               `json:"runtime_build"`
	ArtifactDigest        string               `json:"artifact_digest,omitempty"`
	Context               int                  `json:"context"`
	NumPredict            int                  `json:"num_predict"`
	Sampling              PromptRenderSampling `json:"sampling"`
	ArmA                  ToolRouteIdentity    `json:"arm_a"`
	ArmB                  ToolRouteIdentity    `json:"arm_b"`
	Catalog               *ToolCatalogSummary  `json:"catalog,omitempty"`
	Families              []string             `json:"families"`
	InstancesPerFamily    int                  `json:"instances_per_family"`
	AAControlPairs        int                  `json:"aa_control_pairs"`
	McNemarAlpha          float64              `json:"mcnemar_alpha"`
	MinDiscordantFamilies int                  `json:"min_discordant_families"`
	StopOnFirstRouteFault bool                 `json:"stop_on_first_route_fault"`
	Seed                  uint64               `json:"seed"`
	VerifierDigest        string               `json:"verifier_digest"`
	Pairs                 []ToolRoutePairPlan  `json:"pairs"`
}

// ToolRouteObservation records one privacy-safe slot observation inside a pair.
type ToolRouteObservation struct {
	PairID         string `json:"pair_id"`
	Kind           string `json:"kind"`
	Family         string `json:"family"`
	Arm            string `json:"arm"`
	Slot           int    `json:"slot"`
	OrderIndex     int    `json:"order_index"`
	Outcome        string `json:"outcome"`
	FailureMode    string `json:"failure_mode,omitempty"`
	FaultClass     string `json:"fault_class,omitempty"`
	DoneReason     string `json:"done_reason,omitempty"`
	Truncated      bool   `json:"truncated,omitempty"`
	PromptTokens   *int   `json:"prompt_tokens,omitempty"`
	OutputTokens   *int   `json:"output_tokens,omitempty"`
	ClientDerived  bool   `json:"client_derived,omitempty"`
	VerifierDigest string `json:"verifier_digest"`
}

// ToolRouteArmSummary aggregates verdicts and route faults for one route arm.
type ToolRouteArmSummary struct {
	Arm               string            `json:"arm"`
	Route             ToolRouteIdentity `json:"route"`
	Planned           int               `json:"planned"`
	Graded            int               `json:"graded"`
	Passed            int               `json:"passed"`
	Failed            int               `json:"failed"`
	RouteFaults       int               `json:"route_faults,omitempty"`
	SkippedAfterFault int               `json:"skipped_after_fault,omitempty"`
	Unsupported       int               `json:"unsupported,omitempty"`
	Truncated         int               `json:"truncated,omitempty"`
	PassRate          *float64          `json:"pass_rate,omitempty"`
	WilsonLow         *float64          `json:"wilson_low,omitempty"`
	WilsonHigh        *float64          `json:"wilson_high,omitempty"`
	FailureModes      map[string]int    `json:"failure_modes,omitempty"`
	FaultClasses      map[string]int    `json:"fault_classes,omitempty"`
}

// ToolRouteFamilySummary holds the per-family 2x2 paired verdict table.
type ToolRouteFamilySummary struct {
	Family           string         `json:"family"`
	Need             string         `json:"need"`
	PlannedPairs     int            `json:"planned_pairs"`
	GradedPairs      int            `json:"graded_pairs"`
	BothPass         int            `json:"both_pass"`
	BothFail         int            `json:"both_fail"`
	ArmAOnlyPass     int            `json:"arm_a_only_pass"`
	ArmBOnlyPass     int            `json:"arm_b_only_pass"`
	ArmAFaults       int            `json:"arm_a_faults,omitempty"`
	ArmBFaults       int            `json:"arm_b_faults,omitempty"`
	Discordant       bool           `json:"discordant"`
	ArmAFailureModes map[string]int `json:"arm_a_failure_modes,omitempty"`
	ArmBFailureModes map[string]int `json:"arm_b_failure_modes,omitempty"`
}

// ToolRoutePairedSummary holds the overall paired 2x2 table and McNemar test.
type ToolRoutePairedSummary struct {
	PlannedPairs         int            `json:"planned_pairs"`
	GradedPairs          int            `json:"graded_pairs"`
	BothPass             int            `json:"both_pass"`
	BothFail             int            `json:"both_fail"`
	ArmAOnlyPass         int            `json:"arm_a_only_pass"`
	ArmBOnlyPass         int            `json:"arm_b_only_pass"`
	DiscordantPairs      int            `json:"discordant_pairs"`
	DiscordantFamilies   int            `json:"discordant_families"`
	McNemarPExact        float64        `json:"mcnemar_p_exact"`
	McNemarPMid          float64        `json:"mcnemar_p_mid"`
	McNemarSeparable     bool           `json:"mcnemar_separable"`
	ClearsThreshold      bool           `json:"clears_threshold"`
	FamilyFindings       []string       `json:"family_findings,omitempty"`
	OrderAsymmetryNote   string         `json:"order_asymmetry_note,omitempty"`
	ArmBOnlyFailureModes map[string]int `json:"arm_b_only_failure_modes,omitempty"`
	ArmAOnlyFailureModes map[string]int `json:"arm_a_only_failure_modes,omitempty"`
}

// ToolRouteAAControlSummary measures Arm-A-vs-Arm-A run-to-run noise.
type ToolRouteAAControlSummary struct {
	PlannedPairs    int  `json:"planned_pairs"`
	GradedPairs     int  `json:"graded_pairs"`
	BothPass        int  `json:"both_pass"`
	BothFail        int  `json:"both_fail"`
	DiscordantPairs int  `json:"discordant_pairs"`
	RouteFaults     int  `json:"route_faults,omitempty"`
	Noisy           bool `json:"noisy"`
}

// ToolRouteFaultNotice explains the first route fault and early stop boundary.
type ToolRouteFaultNotice struct {
	FirstFaultPairID     string `json:"first_fault_pair_id"`
	FirstFaultArm        string `json:"first_fault_arm"`
	FirstFaultClass      string `json:"first_fault_class"`
	FirstFaultOrderIndex int    `json:"first_fault_order_index"`
	ArmAFaults           int    `json:"arm_a_faults"`
	ArmBFaults           int    `json:"arm_b_faults"`
	StoppedEarly         bool   `json:"stopped_early"`
	SkippedCells         int    `json:"skipped_cells"`
	RestartAdvisory      string `json:"restart_advisory"`
}

// ToolRouteReport is the derived, replay-verifiable paired route check report.
type ToolRouteReport struct {
	Schema               string                     `json:"schema"`
	Status               string                     `json:"status"`
	PilotDecision        string                     `json:"pilot_decision"`
	Plan                 ToolRoutePlan              `json:"plan"`
	GraderSelfTestPassed bool                       `json:"grader_self_test_passed"`
	ArmA                 ToolRouteArmSummary        `json:"arm_a"`
	ArmB                 ToolRouteArmSummary        `json:"arm_b"`
	Families             []ToolRouteFamilySummary   `json:"families"`
	Paired               ToolRoutePairedSummary     `json:"paired"`
	AAControl            *ToolRouteAAControlSummary `json:"aa_control,omitempty"`
	RouteFault           *ToolRouteFaultNotice      `json:"route_fault,omitempty"`
	Observations         []ToolRouteObservation     `json:"observations,omitempty"`
	Summary              string                     `json:"summary"`
	ScopeLimit           string                     `json:"scope_limit"`
	ReportSHA256         string                     `json:"report_sha256"`
}

// DefaultToolRoutePair constructs the sealed baseline (Arm A) and comparison
// (Arm B) route identities for a backend and requested comparison mode.
func DefaultToolRoutePair(
	backend, armBMode, toolChoice string, parallelToolCalls *bool,
) (ToolRouteIdentity, ToolRouteIdentity, error) {
	backend = strings.ToLower(strings.TrimSpace(backend))
	armBMode = strings.ToLower(strings.TrimSpace(armBMode))
	toolChoice = strings.TrimSpace(toolChoice)
	if armBMode == "" {
		armBMode = ToolRouteArmBModeOAIStream
	}
	if err := validateDeclaredToolControls(toolChoice); err != nil {
		return ToolRouteIdentity{}, ToolRouteIdentity{}, err
	}
	switch backend {
	case "ollama":
		return ollamaToolRoutePair(armBMode, toolChoice, parallelToolCalls)
	case "llama-server", "llamaserver":
		return llamaServerToolRoutePair(armBMode, toolChoice, parallelToolCalls)
	case "openai":
		return openaiToolRoutePair(armBMode, toolChoice, parallelToolCalls)
	default:
		return ToolRouteIdentity{}, ToolRouteIdentity{}, fmt.Errorf("unsupported tool-route backend %q", backend)
	}
}

func validateDeclaredToolControls(toolChoice string) error {
	switch toolChoice {
	case "", "auto", "required", "none":
		return nil
	default:
		return fmt.Errorf("unsupported tool_choice %q (use auto, required, or none)", toolChoice)
	}
}

func ollamaToolRoutePair(armBMode, toolChoice string, parallel *bool) (ToolRouteIdentity, ToolRouteIdentity, error) {
	armA := ToolRouteIdentity{
		Name:              "ollama_native_chat",
		Path:              "/api/chat",
		Stream:            false,
		ReasoningField:    "think=false",
		SamplerExtensions: true,
	}
	switch armBMode {
	case ToolRouteArmBModeOAIStream:
		return armA, ToolRouteIdentity{
			Name:              "ollama_oai_chat_stream",
			Path:              "/v1/chat/completions",
			Stream:            true,
			ToolChoice:        toolChoice,
			ParallelToolCalls: copyBoolPtr(parallel),
			ReasoningField:    "reasoning_effort=none",
			SamplerExtensions: false,
		}, nil
	case ToolRouteArmBModeNativeStream:
		if toolChoice != "" || parallel != nil {
			return ToolRouteIdentity{}, ToolRouteIdentity{}, errors.New("native /api/chat stream does not accept tool_choice or parallel_tool_calls")
		}
		return armA, ToolRouteIdentity{
			Name:              "ollama_native_chat_stream",
			Path:              "/api/chat",
			Stream:            true,
			ReasoningField:    "think=false",
			SamplerExtensions: true,
		}, nil
	case ToolRouteArmBModeOAINonStream:
		return armA, ToolRouteIdentity{
			Name:              "ollama_oai_chat_nonstream",
			Path:              "/v1/chat/completions",
			Stream:            false,
			ToolChoice:        toolChoice,
			ParallelToolCalls: copyBoolPtr(parallel),
			ReasoningField:    "reasoning_effort=none",
			SamplerExtensions: false,
		}, nil
	default:
		return ToolRouteIdentity{}, ToolRouteIdentity{}, fmt.Errorf("unsupported Ollama arm-b mode %q", armBMode)
	}
}

func llamaServerToolRoutePair(armBMode, toolChoice string, parallel *bool) (ToolRouteIdentity, ToolRouteIdentity, error) {
	if armBMode != ToolRouteArmBModeOAIStream {
		return ToolRouteIdentity{}, ToolRouteIdentity{}, fmt.Errorf("llama-server supports only --arm-b %s", ToolRouteArmBModeOAIStream)
	}
	armA := ToolRouteIdentity{
		Name:              "llama_oai_chat_nonstream",
		Path:              "/v1/chat/completions",
		Stream:            false,
		SamplerExtensions: true,
	}
	armB := ToolRouteIdentity{
		Name:              "llama_oai_chat_stream",
		Path:              "/v1/chat/completions",
		Stream:            true,
		ToolChoice:        toolChoice,
		ParallelToolCalls: copyBoolPtr(parallel),
		SamplerExtensions: true,
	}
	return armA, armB, nil
}

func openaiToolRoutePair(armBMode, toolChoice string, parallel *bool) (ToolRouteIdentity, ToolRouteIdentity, error) {
	if armBMode != ToolRouteArmBModeOAIStream {
		return ToolRouteIdentity{}, ToolRouteIdentity{}, fmt.Errorf("openai backend supports only --arm-b %s", ToolRouteArmBModeOAIStream)
	}
	armA := ToolRouteIdentity{
		Name:              "oai_chat_nonstream",
		Path:              "/v1/chat/completions",
		Stream:            false,
		SamplerExtensions: false,
	}
	armB := ToolRouteIdentity{
		Name:              "oai_chat_stream",
		Path:              "/v1/chat/completions",
		Stream:            true,
		ToolChoice:        toolChoice,
		ParallelToolCalls: copyBoolPtr(parallel),
		SamplerExtensions: false,
	}
	return armA, armB, nil
}

func copyBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// NewToolRoutePlan validates and seals a counterbalanced ABBA paired route
// comparison plan before any inference request is sent.
func NewToolRoutePlan(spec ToolRoutePlanSpec) (ToolRoutePlan, error) {
	if err := validateToolRouteSpec(spec); err != nil {
		return ToolRoutePlan{}, err
	}
	families := append([]string(nil), spec.Families...)
	slices.Sort(families)
	pairs, err := sealToolRoutePairs(spec.Pairs, families, spec.InstancesPerFamily, spec.AAControlPairs, spec.Seed)
	if err != nil {
		return ToolRoutePlan{}, err
	}
	var catCopy *ToolCatalogSummary
	if spec.Catalog != nil {
		c := *spec.Catalog
		c.ComplexSchemaKeywords = append([]string(nil), c.ComplexSchemaKeywords...)
		catCopy = &c
	}
	plan := ToolRoutePlan{
		Schema:                ToolRoutePlanSchema,
		ExploratoryOnly:       true,
		Model:                 strings.TrimSpace(spec.Model),
		Backend:               strings.ToLower(strings.TrimSpace(spec.Backend)),
		RuntimeBuild:          strings.TrimSpace(spec.RuntimeBuild),
		ArtifactDigest:        strings.TrimSpace(spec.ArtifactDigest),
		Context:               spec.Context,
		NumPredict:            spec.NumPredict,
		Sampling:              spec.Sampling,
		ArmA:                  spec.ArmA,
		ArmB:                  spec.ArmB,
		Catalog:               catCopy,
		Families:              families,
		InstancesPerFamily:    spec.InstancesPerFamily,
		AAControlPairs:        spec.AAControlPairs,
		McNemarAlpha:          spec.McNemarAlpha,
		MinDiscordantFamilies: spec.MinDiscordantFamilies,
		StopOnFirstRouteFault: true,
		Seed:                  spec.Seed,
		VerifierDigest:        strings.TrimSpace(spec.VerifierDigest),
		Pairs:                 pairs,
	}
	digest, err := hashToolRoutePlan(plan)
	if err != nil {
		return ToolRoutePlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func validateToolRouteSpec(spec ToolRoutePlanSpec) error {
	if strings.TrimSpace(spec.Model) == "" {
		return errors.New("tool-route plan requires model")
	}
	if strings.TrimSpace(spec.RuntimeBuild) == "" {
		return errors.New("tool-route plan requires runtime_build")
	}
	switch strings.ToLower(strings.TrimSpace(spec.Backend)) {
	case "ollama", "llama-server", "openai":
	default:
		return fmt.Errorf("tool-route plan unsupported backend %q", spec.Backend)
	}
	if spec.ArtifactDigest != "" && !sha256DigestPattern.MatchString(strings.TrimSpace(spec.ArtifactDigest)) {
		return errors.New("tool-route plan artifact_digest must be a sha256 digest")
	}
	if !sha256DigestPattern.MatchString(strings.TrimSpace(spec.VerifierDigest)) {
		return errors.New("tool-route plan requires verifier_digest sha256")
	}
	if spec.Context <= 0 || spec.Context > maximumContextTokens {
		return errors.New("tool-route context out of bounds")
	}
	if spec.NumPredict <= 0 || spec.NumPredict > spec.Context {
		return errors.New("tool-route num_predict must be in [1, context]")
	}
	if spec.Sampling.NumPredict != spec.NumPredict {
		return errors.New("tool-route sampling.num_predict must equal num_predict")
	}
	if err := validatePromptRenderSampling(spec.Sampling, spec.Context); err != nil {
		return err
	}
	if err := validateToolRoutePairIdentities(spec.ArmA, spec.ArmB); err != nil {
		return err
	}
	if spec.Catalog != nil {
		if err := validateCatalogSummary(*spec.Catalog); err != nil {
			return err
		}
	}
	return validateToolRouteCounts(spec)
}

func validateToolRouteCounts(spec ToolRoutePlanSpec) error {
	if len(spec.Families) == 0 {
		return errors.New("tool-route plan requires at least one family")
	}
	seenFam := make(map[string]struct{}, len(spec.Families))
	for _, fam := range spec.Families {
		f := strings.TrimSpace(fam)
		if f == "" {
			return errors.New("tool-route plan contains empty family")
		}
		if _, dup := seenFam[f]; dup {
			return fmt.Errorf("tool-route plan duplicates family %q", f)
		}
		seenFam[f] = struct{}{}
	}
	if spec.InstancesPerFamily < 1 || spec.InstancesPerFamily > MaxToolRouteInstancesPerFamily {
		return fmt.Errorf("instances_per_family must be 1..%d", MaxToolRouteInstancesPerFamily)
	}
	if spec.AAControlPairs < 0 || spec.AAControlPairs > MaxToolRouteAAControlPairs {
		return fmt.Errorf("aa_control_pairs must be 0..%d", MaxToolRouteAAControlPairs)
	}
	if math.IsNaN(spec.McNemarAlpha) || math.IsInf(spec.McNemarAlpha, 0) || spec.McNemarAlpha <= 0 || spec.McNemarAlpha > 0.25 {
		return errors.New("mcnemar_alpha must be in (0, 0.25]")
	}
	if spec.MinDiscordantFamilies < 1 || spec.MinDiscordantFamilies > len(spec.Families) {
		return errors.New("min_discordant_families out of bounds")
	}
	expectedPairs := len(spec.Families)*spec.InstancesPerFamily + spec.AAControlPairs
	if expectedPairs == 0 || expectedPairs > maxToolRoutePairs {
		return fmt.Errorf("planned pair count %d out of bounds (1..%d)", expectedPairs, maxToolRoutePairs)
	}
	if len(spec.Pairs) != expectedPairs {
		return fmt.Errorf("tool-route pairs len %d does not match expected %d", len(spec.Pairs), expectedPairs)
	}
	return nil
}

func validateToolRoutePairIdentities(armA, armB ToolRouteIdentity) error {
	for label, route := range map[string]ToolRouteIdentity{"arm_a": armA, "arm_b": armB} {
		if strings.TrimSpace(route.Name) == "" {
			return fmt.Errorf("%s requires name", label)
		}
		if route.Path != "/api/chat" && route.Path != "/v1/chat/completions" {
			return fmt.Errorf("%s path %q must be /api/chat or /v1/chat/completions", label, route.Path)
		}
		if err := validateDeclaredToolControls(route.ToolChoice); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
	}
	if armA.Path == armB.Path && armA.Stream == armB.Stream &&
		armA.ToolChoice == armB.ToolChoice && equalBoolPtr(armA.ParallelToolCalls, armB.ParallelToolCalls) &&
		armA.ReasoningField == armB.ReasoningField && armA.SamplerExtensions == armB.SamplerExtensions {
		return errors.New("arm_a and arm_b route identities must differ")
	}
	return nil
}

func equalBoolPtr(a, b *bool) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sealToolRoutePairs(
	rawPairs []ToolRoutePairPlan, families []string, instancesPerFamily, aaPairs int, seed uint64,
) ([]ToolRoutePairPlan, error) {
	famIdx := make(map[string]int, len(families))
	for i, f := range families {
		famIdx[f] = i
	}
	seenID := make(map[string]struct{}, len(rawPairs))
	pairedPerFam := make(map[string]int, len(families))
	aaCount := 0
	out := make([]ToolRoutePairPlan, len(rawPairs))
	for i, p := range rawPairs {
		clean, err := validateAndOrderPair(p, famIdx, seenID, pairedPerFam, &aaCount, instancesPerFamily, seed)
		if err != nil {
			return nil, fmt.Errorf("pair[%d]: %w", i, err)
		}
		out[i] = clean
	}
	for _, f := range families {
		if pairedPerFam[f] != instancesPerFamily {
			return nil, fmt.Errorf("family %q has %d paired instances, want %d", f, pairedPerFam[f], instancesPerFamily)
		}
	}
	if aaCount != aaPairs {
		return nil, fmt.Errorf("plan has %d aa_control pairs, want %d", aaCount, aaPairs)
	}
	return out, nil
}

func validateAndOrderPair(
	p ToolRoutePairPlan, famIdx map[string]int, seenID map[string]struct{},
	pairedPerFam map[string]int, aaCount *int, instancesPerFamily int, seed uint64,
) (ToolRoutePairPlan, error) {
	p.PairID = strings.TrimSpace(p.PairID)
	p.Family = strings.TrimSpace(p.Family)
	p.Need = strings.TrimSpace(p.Need)
	if p.PairID == "" {
		return ToolRoutePairPlan{}, errors.New("pair_id is empty")
	}
	if _, dup := seenID[p.PairID]; dup {
		return ToolRoutePairPlan{}, fmt.Errorf("duplicate pair_id %q", p.PairID)
	}
	seenID[p.PairID] = struct{}{}
	fIndex, knownFam := famIdx[p.Family]
	if !knownFam {
		return ToolRoutePairPlan{}, fmt.Errorf("unknown family %q", p.Family)
	}
	if p.Need != "tool_calling" && p.Need != "tool_restraint" {
		return ToolRoutePairPlan{}, fmt.Errorf("invalid need %q", p.Need)
	}
	if p.Instance < 1 {
		return ToolRoutePairPlan{}, errors.New("instance must be positive")
	}
	if !sha256DigestPattern.MatchString(p.PromptSHA256) {
		return ToolRoutePairPlan{}, errors.New("prompt_sha256 must be a sha256 digest")
	}
	switch p.Kind {
	case ToolRouteKindPaired:
		if p.Instance > instancesPerFamily {
			return ToolRoutePairPlan{}, fmt.Errorf("paired instance %d exceeds %d", p.Instance, instancesPerFamily)
		}
		wantOrder := abbaOrder(fIndex, p.Instance-1, seed)
		if p.Order == "" {
			p.Order = wantOrder
		} else if p.Order != wantOrder {
			return ToolRoutePairPlan{}, fmt.Errorf("order %q disagrees with sealed ABBA schedule %q", p.Order, wantOrder)
		}
		pairedPerFam[p.Family]++
	case ToolRouteKindAAControl:
		if p.Order == "" {
			p.Order = ToolRouteOrderAA
		} else if p.Order != ToolRouteOrderAA {
			return ToolRoutePairPlan{}, fmt.Errorf("aa_control pair order must be %q", ToolRouteOrderAA)
		}
		*aaCount++
	default:
		return ToolRoutePairPlan{}, fmt.Errorf("unknown pair kind %q", p.Kind)
	}
	return p, nil
}

// abbaOrder assigns a counterbalanced ABBA schedule per family so order bias
// cancels symmetrically across instances 1..4 (ab, ba, ba, ab or its mirror).
func abbaOrder(familyIdx, instanceZeroBased int, seed uint64) string {
	pos := instanceZeroBased % 4
	flip := (seed + uint64(familyIdx)) % 2
	// Base ABBA sequence: slot 0=ab, 1=ba, 2=ba, 3=ab.
	isAB := pos == 0 || pos == 3
	if flip == 1 {
		isAB = !isAB
	}
	if isAB {
		return ToolRouteOrderAB
	}
	return ToolRouteOrderBA
}

func hashToolRoutePlan(plan ToolRoutePlan) (string, error) {
	copyPlan := plan
	copyPlan.PlanSHA256 = ""
	raw, err := json.Marshal(copyPlan)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), nil
}

// Validate checks every sealed plan invariant and verifies PlanSHA256.
func (p ToolRoutePlan) Validate() error {
	if p.Schema != ToolRoutePlanSchema {
		return fmt.Errorf("unexpected tool-route plan schema %q", p.Schema)
	}
	if !p.ExploratoryOnly {
		return errors.New("tool-route v1 plan must stay exploratory_only=true")
	}
	if !p.StopOnFirstRouteFault {
		return errors.New("tool-route v1 plan must keep stop_on_first_route_fault=true")
	}
	rebuilt, err := NewToolRoutePlan(ToolRoutePlanSpec{
		Model:                 p.Model,
		Backend:               p.Backend,
		RuntimeBuild:          p.RuntimeBuild,
		ArtifactDigest:        p.ArtifactDigest,
		Context:               p.Context,
		NumPredict:            p.NumPredict,
		Sampling:              p.Sampling,
		ArmA:                  p.ArmA,
		ArmB:                  p.ArmB,
		Catalog:               p.Catalog,
		Families:              p.Families,
		InstancesPerFamily:    p.InstancesPerFamily,
		AAControlPairs:        p.AAControlPairs,
		McNemarAlpha:          p.McNemarAlpha,
		MinDiscordantFamilies: p.MinDiscordantFamilies,
		Seed:                  p.Seed,
		VerifierDigest:        p.VerifierDigest,
		Pairs:                 p.Pairs,
	})
	if err != nil {
		return err
	}
	if rebuilt.PlanSHA256 != p.PlanSHA256 {
		return errors.New("tool-route plan_sha256 does not match plan contents")
	}
	return nil
}
