package experiment

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	// ToolCatalogPlanSchema versions the sealed saved-catalog experiment plan.
	ToolCatalogPlanSchema = "fitr.experiment.tool-catalog.plan.v1"
	// ToolCatalogReportSchema versions the derived saved-catalog experiment report.
	ToolCatalogReportSchema = "fitr.experiment.tool-catalog.report.v1"

	ToolCatalogArmBaseline  = "baseline_fanout"
	ToolCatalogArmSelection = "catalog_fanout"
	ToolCatalogArmRestraint = "catalog_restraint"

	ToolCatalogDispPassed         = "passed"
	ToolCatalogDispFailed         = "failed"
	ToolCatalogDispContextLimit   = "context_limit"
	ToolCatalogDispSchemaIncompat = "schema_incompatible"
	ToolCatalogDispTransportFault = "transport_fault"

	ToolCatalogStatusPass           = "pass"
	ToolCatalogStatusDegraded       = "degraded"
	ToolCatalogStatusContextLimit   = "context_limit"
	ToolCatalogStatusSchemaIncompat = "schema_incompatible"
	ToolCatalogStatusInconclusive   = "inconclusive"
	ToolCatalogStatusPlanned        = "planned"

	DefaultToolCatalogOutReserve   = 512
	DefaultToolCatalogTrialsPerArm = 8
	MaxToolCatalogTrialsPerArm     = 32

	toolCatalogScopeLimit = "Covers first-turn tool selection and restraint against one saved catalog on one runtime at the declared context; does not establish multi-turn agent sessions, tool-result handling, growing transcripts, or hosts that ignore num_ctx. No catalog tool names, descriptions, local paths, or raw model outputs are retained."
)

// ToolCatalogPlanSpec holds inputs used to seal a saved-catalog experiment plan
// before any inference occurs.
type ToolCatalogPlanSpec struct {
	Model           string
	Backend         string
	DeclaredContext int
	OutputReserve   int
	TrialsPerArm    int
	Seed            uint64
	IncludeBaseline bool
	Catalog         ToolCatalogSummary
}

// ToolCatalogPlan is sealed before any chat request is dispatched.
type ToolCatalogPlan struct {
	Schema          string             `json:"schema"`
	Model           string             `json:"model"`
	Backend         string             `json:"backend,omitempty"`
	DeclaredContext int                `json:"declared_context"`
	OutputReserve   int                `json:"output_reserve"`
	ContextPolicy   string             `json:"context_policy"`
	Arms            []string           `json:"arms"`
	TrialsPerArm    int                `json:"trials_per_arm"`
	Seed            uint64             `json:"seed"`
	Catalog         ToolCatalogSummary `json:"catalog"`
	Sampling        ollama.Sampling    `json:"sampling"`
	PlanSHA256      string             `json:"plan_sha256"`
}

// ToolCatalogTrial records one privacy-safe trial observation.
type ToolCatalogTrial struct {
	Arm          string  `json:"arm"`
	TrialIndex   int     `json:"trial_index"`
	Seed         uint64  `json:"seed"`
	Disposition  string  `json:"disposition"`
	FailureMode  string  `json:"failure_mode,omitempty"`
	PromptTokens *int    `json:"prompt_tokens,omitempty"`
	RuntimeNCtx  *int    `json:"runtime_n_ctx,omitempty"`
	OutputTokens *int    `json:"output_tokens,omitempty"`
	CachedTokens *int    `json:"cached_tokens,omitempty"`
	WallSeconds  float64 `json:"wall_seconds,omitempty"`
}

// ToolCatalogArmSummary summarizes outcomes and prompt sizes for one arm.
type ToolCatalogArmSummary struct {
	Arm                string         `json:"arm"`
	PlannedTrials      int            `json:"planned_trials"`
	GradedTrials       int            `json:"graded_trials"`
	Passed             int            `json:"passed"`
	Failed             int            `json:"failed"`
	ContextLimits      int            `json:"context_limits,omitempty"`
	SchemaIncompatible int            `json:"schema_incompatible,omitempty"`
	TransportFaults    int            `json:"transport_faults,omitempty"`
	PassRate           *float64       `json:"pass_rate,omitempty"`
	WilsonLow          *float64       `json:"wilson_low,omitempty"`
	WilsonHigh         *float64       `json:"wilson_high,omitempty"`
	FailureModes       map[string]int `json:"failure_modes,omitempty"`
	PromptTokensMin    *int           `json:"prompt_tokens_min,omitempty"`
	PromptTokensMedian *int           `json:"prompt_tokens_median,omitempty"`
	PromptTokensMax    *int           `json:"prompt_tokens_max,omitempty"`
}

// ToolCatalogContextAdvice states the measured catalog context footprint and
// whether the declared context fit the catalog plus output reserve.
type ToolCatalogContextAdvice struct {
	DeclaredContext            int      `json:"declared_context"`
	OutputReserve              int      `json:"output_reserve"`
	BaselinePromptTokensMedian *int     `json:"baseline_prompt_tokens_median,omitempty"`
	CatalogPromptTokensMedian  *int     `json:"catalog_prompt_tokens_median,omitempty"`
	CatalogPromptTokensMax     *int     `json:"catalog_prompt_tokens_max,omitempty"`
	CatalogOverheadTokens      *int     `json:"catalog_overhead_tokens,omitempty"`
	CatalogOverheadRatio       *float64 `json:"catalog_overhead_ratio,omitempty"`
	MinimumContextTokens       *int     `json:"minimum_context_tokens,omitempty"`
	RecommendedAdviseContext   *int     `json:"recommended_advise_context,omitempty"`
	FitsDeclaredContext        *bool    `json:"fits_declared_context,omitempty"`
	Advice                     string   `json:"advice"`
}

// ToolCatalogReport is the sealed, replay-verifiable saved-catalog experiment report.
type ToolCatalogReport struct {
	Schema                 string                   `json:"schema"`
	Status                 string                   `json:"status"`
	Plan                   ToolCatalogPlan          `json:"plan"`
	GraderSelfTestPassed   bool                     `json:"grader_self_test_passed"`
	Arms                   []ToolCatalogArmSummary  `json:"arms"`
	BaselineVsCatalogDelta *float64                 `json:"baseline_vs_catalog_delta,omitempty"`
	ContextAdvice          ToolCatalogContextAdvice `json:"context_advice"`
	Trials                 []ToolCatalogTrial       `json:"trials,omitempty"`
	ScopeLimit             string                   `json:"scope_limit"`
	ReportSHA256           string                   `json:"report_sha256"`
}

// NewToolCatalogPlan validates and seals a saved-catalog experiment plan before
// any model request is sent.
func NewToolCatalogPlan(spec ToolCatalogPlanSpec) (ToolCatalogPlan, error) {
	model := strings.TrimSpace(spec.Model)
	if model == "" {
		return ToolCatalogPlan{}, errors.New("model is required")
	}
	if spec.OutputReserve <= 0 {
		return ToolCatalogPlan{}, errors.New("output reserve must be positive")
	}
	if spec.DeclaredContext <= spec.OutputReserve || spec.DeclaredContext > 16*1024*1024 {
		return ToolCatalogPlan{}, errors.New("declared context must exceed output reserve and stay bounded")
	}
	if spec.TrialsPerArm < 1 || spec.TrialsPerArm > MaxToolCatalogTrialsPerArm {
		return ToolCatalogPlan{}, fmt.Errorf("trials per arm must be 1..%d", MaxToolCatalogTrialsPerArm)
	}
	if err := validateCatalogSummary(spec.Catalog); err != nil {
		return ToolCatalogPlan{}, err
	}
	arms := []string{ToolCatalogArmSelection, ToolCatalogArmRestraint}
	if spec.IncludeBaseline {
		arms = []string{ToolCatalogArmBaseline, ToolCatalogArmSelection, ToolCatalogArmRestraint}
	}
	plan := ToolCatalogPlan{
		Schema:          ToolCatalogPlanSchema,
		Model:           model,
		Backend:         strings.TrimSpace(spec.Backend),
		DeclaredContext: spec.DeclaredContext,
		OutputReserve:   spec.OutputReserve,
		ContextPolicy:   string(ollama.PreserveContextV1),
		Arms:            arms,
		TrialsPerArm:    spec.TrialsPerArm,
		Seed:            spec.Seed,
		Catalog:         spec.Catalog,
		Sampling:        ollama.Deterministic(spec.OutputReserve, spec.DeclaredContext),
	}
	digest, err := hashToolCatalogPlan(plan)
	if err != nil {
		return ToolCatalogPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func validateCatalogSummary(sum ToolCatalogSummary) error {
	if !strings.HasPrefix(sum.CatalogSHA256, "sha256:") || len(sum.CatalogSHA256) != len("sha256:")+64 {
		return errors.New("catalog_sha256 must be a sha256 digest")
	}
	if sum.ToolCount < 1 || sum.ToolCount > MaxToolCatalogTools {
		return errors.New("catalog tool_count out of bounds")
	}
	if sum.SchemaBytes <= 0 || sum.RawBytes <= 0 || sum.RawBytes > MaxToolCatalogBytes {
		return errors.New("catalog byte counts out of bounds")
	}
	if sum.ComplexSchemaToolCount < 0 || sum.ComplexSchemaToolCount > sum.ToolCount {
		return errors.New("catalog complex_schema_tool_count out of bounds")
	}
	return nil
}

func hashToolCatalogPlan(plan ToolCatalogPlan) (string, error) {
	copyPlan := plan
	copyPlan.PlanSHA256 = ""
	raw, err := json.Marshal(copyPlan)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), nil
}

// Validate checks a sealed ToolCatalogPlan's fields and PlanSHA256 digest.
func (p ToolCatalogPlan) Validate() error {
	if p.Schema != ToolCatalogPlanSchema {
		return fmt.Errorf("unexpected plan schema %q", p.Schema)
	}
	if strings.TrimSpace(p.Model) == "" {
		return errors.New("plan model is empty")
	}
	if p.OutputReserve <= 0 || p.DeclaredContext <= p.OutputReserve || p.DeclaredContext > 16*1024*1024 {
		return errors.New("plan context or output reserve is invalid")
	}
	if p.ContextPolicy != string(ollama.PreserveContextV1) {
		return fmt.Errorf("plan context_policy must be %q", ollama.PreserveContextV1)
	}
	if p.TrialsPerArm < 1 || p.TrialsPerArm > MaxToolCatalogTrialsPerArm {
		return errors.New("plan trials_per_arm out of bounds")
	}
	if err := validateCatalogSummary(p.Catalog); err != nil {
		return err
	}
	if !validPlanArms(p.Arms) {
		return errors.New("plan arms must include catalog_fanout and catalog_restraint without duplicates")
	}
	wantSampling := ollama.Deterministic(p.OutputReserve, p.DeclaredContext)
	if p.Sampling != wantSampling {
		return errors.New("plan sampling does not match deterministic policy")
	}
	wantDigest, err := hashToolCatalogPlan(p)
	if err != nil {
		return err
	}
	if p.PlanSHA256 != wantDigest {
		return errors.New("plan_sha256 does not match plan contents")
	}
	return nil
}

func validPlanArms(arms []string) bool {
	if len(arms) < 2 || len(arms) > 3 {
		return false
	}
	seen := make(map[string]struct{}, len(arms))
	for _, arm := range arms {
		switch arm {
		case ToolCatalogArmBaseline, ToolCatalogArmSelection, ToolCatalogArmRestraint:
		default:
			return false
		}
		if _, dup := seen[arm]; dup {
			return false
		}
		seen[arm] = struct{}{}
	}
	_, hasSel := seen[ToolCatalogArmSelection]
	_, hasRes := seen[ToolCatalogArmRestraint]
	return hasSel && hasRes
}

// ClassifyToolCatalogError separates recognized runtime context refusals and
// tool-schema conversion rejections from transport faults.
func ClassifyToolCatalogError(err error) (string, *int, *int) {
	if err == nil {
		return "", nil, nil
	}
	if overflow, ok := ollama.AsContextOverflow(err); ok {
		var promptToks, nctx *int
		if overflow.PromptTokens > 0 {
			promptToks = new(overflow.PromptTokens)
		}
		if overflow.NCtx > 0 {
			nctx = new(overflow.NCtx)
		}
		return ToolCatalogDispContextLimit, promptToks, nctx
	}
	if errors.Is(err, ollama.ErrContextOverflow) {
		return ToolCatalogDispContextLimit, nil, nil
	}
	lower := strings.ToLower(err.Error())
	if looksLikeSchemaIncompatibility(lower) {
		return ToolCatalogDispSchemaIncompat, nil, nil
	}
	return ToolCatalogDispTransportFault, nil, nil
}

func looksLikeSchemaIncompatibility(lower string) bool {
	schemaHints := []string{
		"json schema", "grammar", "inputschema", "unsupported schema",
		"unsupported keyword", "oneof", "anyof", "$ref", "if/then",
		"invalid tool", "tool schema", "function parameters",
	}
	for _, hint := range schemaHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// DeriveToolCatalogReport recomputes every arm summary, Wilson interval,
// context footprint estimate, status, and digest from a sealed plan and trials.
func DeriveToolCatalogReport(plan ToolCatalogPlan, trials []ToolCatalogTrial) (ToolCatalogReport, error) {
	if err := plan.Validate(); err != nil {
		return ToolCatalogReport{}, fmt.Errorf("invalid plan: %w", err)
	}
	byArm, err := groupAndValidateTrials(plan, trials)
	if err != nil {
		return ToolCatalogReport{}, err
	}
	summaries := make([]ToolCatalogArmSummary, 0, len(plan.Arms))
	for _, arm := range plan.Arms {
		summaries = append(summaries, summarizeToolCatalogArm(arm, plan.TrialsPerArm, byArm[arm]))
	}
	advice := buildToolCatalogContextAdvice(plan, summaries, trials)
	delta := computeBaselineVsCatalogDelta(summaries)
	status := deriveToolCatalogStatus(plan, summaries, len(trials))

	report := ToolCatalogReport{
		Schema:                 ToolCatalogReportSchema,
		Status:                 status,
		Plan:                   plan,
		GraderSelfTestPassed:   true,
		Arms:                   summaries,
		BaselineVsCatalogDelta: delta,
		ContextAdvice:          advice,
		Trials:                 trials,
		ScopeLimit:             toolCatalogScopeLimit,
	}
	digest, err := hashToolCatalogReport(report)
	if err != nil {
		return ToolCatalogReport{}, err
	}
	report.ReportSHA256 = digest
	return report, nil
}

// ReplayToolCatalogReport decodes a saved JSON report strictly, verifies its
// sealed plan digest, re-derives every summary and status, and rejects any
// tampering or drift.
func ReplayToolCatalogReport(raw []byte) (ToolCatalogReport, error) {
	var saved ToolCatalogReport
	if err := strictjson.UnmarshalExact(raw, &saved); err != nil {
		return ToolCatalogReport{}, fmt.Errorf("strict decode tool-catalog report: %w", err)
	}
	if saved.Schema != ToolCatalogReportSchema {
		return ToolCatalogReport{}, fmt.Errorf("unexpected report schema %q", saved.Schema)
	}
	if !saved.GraderSelfTestPassed {
		return ToolCatalogReport{}, errors.New("report lacks passing grader self-test")
	}
	recomputed, err := DeriveToolCatalogReport(saved.Plan, saved.Trials)
	if err != nil {
		return ToolCatalogReport{}, err
	}
	if !reflect.DeepEqual(recomputed, saved) {
		return ToolCatalogReport{}, errors.New("derived tool-catalog report differs from saved payload")
	}
	return recomputed, nil
}

func hashToolCatalogReport(report ToolCatalogReport) (string, error) {
	copyReport := report
	copyReport.ReportSHA256 = ""
	raw, err := json.Marshal(copyReport)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), nil
}

func groupAndValidateTrials(plan ToolCatalogPlan, trials []ToolCatalogTrial) (map[string][]ToolCatalogTrial, error) {
	allowed := make(map[string]struct{}, len(plan.Arms))
	for _, arm := range plan.Arms {
		allowed[arm] = struct{}{}
	}
	byArm := make(map[string][]ToolCatalogTrial, len(plan.Arms))
	seen := make(map[string]struct{}, len(trials))
	for idx, tr := range trials {
		if err := validateOneTrial(plan, allowed, seen, tr, idx); err != nil {
			return nil, err
		}
		byArm[tr.Arm] = append(byArm[tr.Arm], tr)
	}
	return byArm, nil
}

func validateOneTrial(
	plan ToolCatalogPlan, allowed, seen map[string]struct{}, tr ToolCatalogTrial, idx int,
) error {
	if _, ok := allowed[tr.Arm]; !ok {
		return fmt.Errorf("trial[%d] arm %q is not in sealed plan", idx, tr.Arm)
	}
	if tr.TrialIndex < 1 || tr.TrialIndex > plan.TrialsPerArm {
		return fmt.Errorf("trial[%d] trial_index %d out of 1..%d", idx, tr.TrialIndex, plan.TrialsPerArm)
	}
	wantSeed := plan.Seed + uint64(tr.TrialIndex-1)
	if tr.Seed != wantSeed {
		return fmt.Errorf("trial[%d] seed %d does not match planned seed %d", idx, tr.Seed, wantSeed)
	}
	key := fmt.Sprintf("%s#%d", tr.Arm, tr.TrialIndex)
	if _, dup := seen[key]; dup {
		return fmt.Errorf("duplicate trial %s", key)
	}
	seen[key] = struct{}{}
	if err := validateTrialDisposition(tr, idx); err != nil {
		return err
	}
	return validateTrialCounts(tr, idx)
}

func validateTrialDisposition(tr ToolCatalogTrial, idx int) error {
	switch tr.Disposition {
	case ToolCatalogDispPassed:
		if tr.FailureMode != "" {
			return fmt.Errorf("trial[%d] passed trial must not set failure_mode", idx)
		}
	case ToolCatalogDispFailed:
		if !validToolCatalogFailureMode(tr.FailureMode) {
			return fmt.Errorf("trial[%d] invalid failure_mode %q", idx, tr.FailureMode)
		}
	case ToolCatalogDispContextLimit, ToolCatalogDispSchemaIncompat, ToolCatalogDispTransportFault:
		if tr.FailureMode != "" {
			return fmt.Errorf("trial[%d] %s disposition must not set failure_mode", idx, tr.Disposition)
		}
	default:
		return fmt.Errorf("trial[%d] unknown disposition %q", idx, tr.Disposition)
	}
	return nil
}

func validateTrialCounts(tr ToolCatalogTrial, idx int) error {
	if tr.PromptTokens != nil && *tr.PromptTokens <= 0 {
		return fmt.Errorf("trial[%d] prompt_tokens must be positive", idx)
	}
	if tr.RuntimeNCtx != nil && *tr.RuntimeNCtx <= 0 {
		return fmt.Errorf("trial[%d] runtime_n_ctx must be positive", idx)
	}
	if tr.OutputTokens != nil && *tr.OutputTokens < 0 {
		return fmt.Errorf("trial[%d] output_tokens must be non-negative", idx)
	}
	if tr.CachedTokens != nil && *tr.CachedTokens < 0 {
		return fmt.Errorf("trial[%d] cached_tokens must be non-negative", idx)
	}
	if math.IsNaN(tr.WallSeconds) || math.IsInf(tr.WallSeconds, 0) || tr.WallSeconds < 0 {
		return fmt.Errorf("trial[%d] wall_seconds must be finite and non-negative", idx)
	}
	return nil
}

func validToolCatalogFailureMode(mode string) bool {
	switch mode {
	case "no_call", "prose_channel", "wrong_name", "extra_calls", "bad_json",
		"missing_param", "wrong_type", "extra_param", "wrong_value",
		"restraint_called_tool", "restraint_empty_answer", "other_failure":
		return true
	default:
		return false
	}
}

func summarizeToolCatalogArm(arm string, planned int, trials []ToolCatalogTrial) ToolCatalogArmSummary {
	sum := ToolCatalogArmSummary{
		Arm:           arm,
		PlannedTrials: planned,
	}
	var promptTokens []int
	modes := make(map[string]int)
	for _, tr := range trials {
		if tr.PromptTokens != nil && *tr.PromptTokens > 0 {
			promptTokens = append(promptTokens, *tr.PromptTokens)
		}
		switch tr.Disposition {
		case ToolCatalogDispPassed:
			sum.GradedTrials++
			sum.Passed++
		case ToolCatalogDispFailed:
			sum.GradedTrials++
			sum.Failed++
			modes[tr.FailureMode]++
		case ToolCatalogDispContextLimit:
			sum.ContextLimits++
		case ToolCatalogDispSchemaIncompat:
			sum.SchemaIncompatible++
		case ToolCatalogDispTransportFault:
			sum.TransportFaults++
		}
	}
	if sum.GradedTrials > 0 {
		rate := round4(float64(sum.Passed) / float64(sum.GradedTrials))
		ci := stats.Wilson(sum.Passed, sum.GradedTrials)
		sum.PassRate = new(rate)
		sum.WilsonLow = new(round4(ci.Lo))
		sum.WilsonHigh = new(round4(ci.Hi))
	}
	if len(modes) > 0 {
		sum.FailureModes = modes
	}
	if len(promptTokens) > 0 {
		sort.Ints(promptTokens)
		sum.PromptTokensMin = new(promptTokens[0])
		sum.PromptTokensMedian = new(medianInt(promptTokens))
		sum.PromptTokensMax = new(promptTokens[len(promptTokens)-1])
	}
	return sum
}

func buildToolCatalogContextAdvice(
	plan ToolCatalogPlan, summaries []ToolCatalogArmSummary, trials []ToolCatalogTrial,
) ToolCatalogContextAdvice {
	advice := ToolCatalogContextAdvice{
		DeclaredContext: plan.DeclaredContext,
		OutputReserve:   plan.OutputReserve,
	}
	var baselinePrompts, catalogPrompts []int
	catalogContextLimits := 0
	for _, tr := range trials {
		if tr.Arm == ToolCatalogArmBaseline {
			if tr.PromptTokens != nil && *tr.PromptTokens > 0 {
				baselinePrompts = append(baselinePrompts, *tr.PromptTokens)
			}
			continue
		}
		if tr.Disposition == ToolCatalogDispContextLimit {
			catalogContextLimits++
		}
		if tr.PromptTokens != nil && *tr.PromptTokens > 0 {
			catalogPrompts = append(catalogPrompts, *tr.PromptTokens)
		}
	}
	if len(baselinePrompts) > 0 {
		sort.Ints(baselinePrompts)
		advice.BaselinePromptTokensMedian = new(medianInt(baselinePrompts))
	}
	if len(catalogPrompts) > 0 {
		sort.Ints(catalogPrompts)
		med := medianInt(catalogPrompts)
		maxTok := catalogPrompts[len(catalogPrompts)-1]
		advice.CatalogPromptTokensMedian = new(med)
		advice.CatalogPromptTokensMax = new(maxTok)
		minCtx := maxTok + plan.OutputReserve
		advice.MinimumContextTokens = new(minCtx)
		rec := nextAdviseContext(minCtx)
		advice.RecommendedAdviseContext = new(rec)
		fits := catalogContextLimits == 0 && minCtx <= plan.DeclaredContext
		advice.FitsDeclaredContext = new(fits)
		if advice.BaselinePromptTokensMedian != nil && *advice.BaselinePromptTokensMedian > 0 {
			overhead := med - *advice.BaselinePromptTokensMedian
			ratio := round2(float64(med) / float64(*advice.BaselinePromptTokensMedian))
			advice.CatalogOverheadTokens = new(overhead)
			advice.CatalogOverheadRatio = new(ratio)
		}
	} else if catalogContextLimits > 0 {
		advice.FitsDeclaredContext = new(false)
	}
	advice.Advice = formatContextAdviceText(plan, advice, catalogContextLimits, summaries)
	return advice
}

func formatContextAdviceText(
	plan ToolCatalogPlan, advice ToolCatalogContextAdvice, catalogContextLimits int, summaries []ToolCatalogArmSummary,
) string {
	if advice.MinimumContextTokens != nil {
		minCtx := *advice.MinimumContextTokens
		rec := *advice.RecommendedAdviseContext
		maxTok := *advice.CatalogPromptTokensMax
		if advice.FitsDeclaredContext != nil && !*advice.FitsDeclaredContext {
			return fmt.Sprintf(
				"this catalog needs at least %d tokens on this runtime (measured %d prompt tokens + %d output reserve; declared %d refused); size memory with: fitr advise %s --ctx %d",
				minCtx, maxTok, plan.OutputReserve, plan.DeclaredContext, plan.Model, rec,
			)
		}
		headroom := plan.DeclaredContext - minCtx
		return fmt.Sprintf(
			"this catalog needs at least %d tokens on this runtime (measured %d prompt tokens + %d output reserve); fits declared context %d (%d tokens headroom)",
			minCtx, maxTok, plan.OutputReserve, plan.DeclaredContext, headroom,
		)
	}
	if catalogContextLimits > 0 {
		return fmt.Sprintf(
			"the serving runtime refused this catalog at declared context %d without reporting prompt_eval_count; raise --ctx and size memory with fitr advise %s --ctx <N>",
			plan.DeclaredContext, plan.Model,
		)
	}
	if hasAnyGradedCatalog(summaries) {
		return fmt.Sprintf(
			"catalog ran at declared context %d, but the runtime did not report prompt_eval_count; context need remains unmeasured",
			plan.DeclaredContext,
		)
	}
	return fmt.Sprintf(
		"plan sealed for %d catalog tools (%d schema bytes) at declared context %d; run live to measure turn-0 prompt tokens",
		plan.Catalog.ToolCount, plan.Catalog.SchemaBytes, plan.DeclaredContext,
	)
}

func hasAnyGradedCatalog(summaries []ToolCatalogArmSummary) bool {
	for _, s := range summaries {
		if (s.Arm == ToolCatalogArmSelection || s.Arm == ToolCatalogArmRestraint) && s.GradedTrials > 0 {
			return true
		}
	}
	return false
}

func computeBaselineVsCatalogDelta(summaries []ToolCatalogArmSummary) *float64 {
	var baseRate, catRate *float64
	for _, s := range summaries {
		switch s.Arm {
		case ToolCatalogArmBaseline:
			baseRate = s.PassRate
		case ToolCatalogArmSelection:
			catRate = s.PassRate
		}
	}
	if baseRate == nil || catRate == nil {
		return nil
	}
	return new(round4(*catRate - *baseRate))
}

func deriveToolCatalogStatus(plan ToolCatalogPlan, summaries []ToolCatalogArmSummary, totalTrials int) string {
	if totalTrials == 0 {
		return ToolCatalogStatusPlanned
	}
	catalogLimits := 0
	catalogSchemaErrs := 0
	transportFaults := 0
	incomplete := false
	catalogFailures := 0
	for _, s := range summaries {
		isCatalog := s.Arm == ToolCatalogArmSelection || s.Arm == ToolCatalogArmRestraint
		if isCatalog {
			catalogLimits += s.ContextLimits
			catalogSchemaErrs += s.SchemaIncompatible
			catalogFailures += s.Failed
		}
		transportFaults += s.TransportFaults
		observed := s.GradedTrials + s.ContextLimits + s.SchemaIncompatible + s.TransportFaults
		if observed != plan.TrialsPerArm {
			incomplete = true
		}
	}
	switch {
	case catalogLimits > 0:
		return ToolCatalogStatusContextLimit
	case catalogSchemaErrs > 0:
		return ToolCatalogStatusSchemaIncompat
	case transportFaults > 0 || incomplete:
		return ToolCatalogStatusInconclusive
	case catalogFailures > 0:
		return ToolCatalogStatusDegraded
	default:
		return ToolCatalogStatusPass
	}
}

func nextAdviseContext(minTokens int) int {
	// Round up to a practical 4096-token boundary for `fitr advise --ctx`.
	const step = 4096
	if minTokens <= step {
		return step
	}
	rem := minTokens % step
	if rem == 0 {
		return minTokens
	}
	return minTokens + (step - rem)
}

func medianInt(sorted []int) int {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
