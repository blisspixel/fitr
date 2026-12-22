package experiment

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	ReasoningPlanSchema         = "fitr.experiment.reasoning.plan.v1"
	ReasoningReportSchema       = "fitr.experiment.reasoning.report.v1"
	ReasoningConditionDisabled  = "thinking_disabled"
	ReasoningConditionEnabled   = "thinking_enabled"
	ReasoningOrderDisabledFirst = "disabled_first"
	ReasoningOrderEnabledFirst  = "enabled_first"
	ReasoningStatusCompleted    = "completed"
	ReasoningStatusUnsupported  = "capability_unsupported"
	maxReasoningTasks           = 64
	maxReasoningReportBytes     = 1 << 20
)

type ReasoningTaskPlan struct {
	TaskID              string `json:"task_id"`
	Need                string `json:"need"`
	Family              string `json:"family"`
	PromptSHA256        string `json:"prompt_sha256"`
	DisabledTokenSHA256 string `json:"disabled_token_sha256"`
	DisabledTokenCount  int    `json:"disabled_token_count"`
	EnabledTokenSHA256  string `json:"enabled_token_sha256,omitempty"`
	EnabledTokenCount   int    `json:"enabled_token_count,omitempty"`
	Order               string `json:"order"`
}

type ReasoningPlan struct {
	Schema             string               `json:"schema"`
	PlanSHA256         string               `json:"plan_sha256"`
	ExploratoryOnly    bool                 `json:"exploratory_only"`
	ServerBuildSHA256  string               `json:"server_build_sha256"`
	ArtifactDigest     string               `json:"artifact_digest"`
	Context            int                  `json:"context"`
	TemplateSupport    string               `json:"template_support"`
	TemplateSHA256     string               `json:"template_sha256,omitempty"`
	DisabledNumPredict int                  `json:"disabled_num_predict"`
	EnabledNumPredict  int                  `json:"enabled_num_predict"`
	Sampling           PromptRenderSampling `json:"sampling"`
	VerifierDigest     string               `json:"verifier_digest"`
	Seed               uint64               `json:"seed"`
	Tasks              []ReasoningTaskPlan  `json:"tasks"`
}

type ReasoningObservation struct {
	TaskID               string  `json:"task_id"`
	Condition            string  `json:"condition"`
	OrderIndex           int     `json:"order_index"`
	PredictedTokens      int     `json:"predicted_tokens"`
	Truncated            bool    `json:"truncated"`
	Outcome              string  `json:"outcome"`
	ReasoningDisposition string  `json:"reasoning_disposition,omitempty"`
	ThinkingChars        int     `json:"thinking_chars,omitempty"`
	DecodeTPS            float64 `json:"decode_tps"`
	VerifierDigest       string  `json:"verifier_digest"`
	Reason               string  `json:"reason,omitempty"`
}

type ReasoningConditionSummary struct {
	Condition            string `json:"condition"`
	Total                int    `json:"total"`
	Passed               int    `json:"passed"`
	Failed               int    `json:"failed"`
	Truncated            int    `json:"truncated"`
	BudgetStarvation     int    `json:"budget_starvation"`
	UnclosedTraces       int    `json:"unclosed_traces"`
	ThinkingLoops        int    `json:"thinking_loops"`
	Errors               int    `json:"errors"`
	Unavailable          int    `json:"unavailable"`
	Inconclusive         int    `json:"inconclusive"`
	TotalPredictedTokens int    `json:"total_predicted_tokens"`
}

type ReasoningPairedSummary struct {
	PairedTasks                  int                    `json:"paired_tasks"`
	BothPass                     int                    `json:"both_pass"`
	BothFail                     int                    `json:"both_fail"`
	DisabledOnlyPass             int                    `json:"disabled_only_pass"`
	EnabledOnlyPass              int                    `json:"enabled_only_pass"`
	McNemarPExact                float64                `json:"mcnemar_p_exact"`
	McNemarPMid                  float64                `json:"mcnemar_p_mid"`
	McNemarSeparable             bool                   `json:"mcnemar_separable"`
	StarvationFlippedToFail      int                    `json:"starvation_flipped_to_fail"`
	TokenDeltaCrossover          *stats.CrossoverResult `json:"token_delta_crossover,omitempty"`
	TokenDeltaPermutationP       *float64               `json:"token_delta_permutation_p,omitempty"`
	TokenDeltaPermutationSep     bool                   `json:"token_delta_permutation_separable,omitempty"`
	TokenDeltaHodgesLehmannDelta *float64               `json:"token_delta_hodges_lehmann,omitempty"`
}

type ReasoningReport struct {
	Schema       string                    `json:"schema"`
	Plan         ReasoningPlan             `json:"plan"`
	Observations []ReasoningObservation    `json:"observations"`
	Disabled     ReasoningConditionSummary `json:"disabled"`
	Enabled      ReasoningConditionSummary `json:"enabled"`
	Paired       *ReasoningPairedSummary   `json:"paired,omitempty"`
	Status       string                    `json:"status"`
	Summary      string                    `json:"summary"`
}

// NewReasoningPlan seals a counterbalanced paired thinking-disabled versus
// bounded thinking-enabled plan (#229) without storing raw prompts or outputs.
func NewReasoningPlan(input ReasoningPlan) (ReasoningPlan, error) {
	if err := validateReasoningHeader(&input); err != nil {
		return ReasoningPlan{}, err
	}
	if len(input.Tasks) == 0 || len(input.Tasks) > maxReasoningTasks {
		return ReasoningPlan{}, fmt.Errorf("reasoning plan requires 1 to %d tasks", maxReasoningTasks)
	}
	orders := counterbalanceOrders(len(input.Tasks), input.Seed, ReasoningOrderDisabledFirst, ReasoningOrderEnabledFirst)
	tasks := make([]ReasoningTaskPlan, len(input.Tasks))
	seen := make(map[string]bool, len(input.Tasks))
	for i, task := range input.Tasks {
		if err := validateReasoningTask(&task, input, seen); err != nil {
			return ReasoningPlan{}, err
		}
		if task.Order == "" {
			task.Order = orders[i]
		} else if task.Order != orders[i] {
			return ReasoningPlan{}, errors.New("reasoning task order disagrees with sealed seed")
		}
		tasks[i] = task
	}
	plan := input
	plan.Schema = ReasoningPlanSchema
	plan.PlanSHA256 = ""
	plan.Tasks = tasks
	digest, err := factorDigest("reasoning_plan", plan)
	if err != nil {
		return ReasoningPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func validateReasoningHeader(p *ReasoningPlan) error {
	if !p.ExploratoryOnly {
		return errors.New("reasoning v1 plans must stay exploratory_only=true")
	}
	for _, pair := range []struct{ name, val string }{
		{"server_build_sha256", p.ServerBuildSHA256},
		{"artifact_digest", p.ArtifactDigest},
		{"verifier_digest", p.VerifierDigest},
	} {
		if !sha256DigestPattern.MatchString(pair.val) {
			return fmt.Errorf("invalid %s", pair.name)
		}
	}
	if p.Context <= 0 || p.Context > maximumContextTokens {
		return errors.New("context must be between 1 and maximum context tokens")
	}
	if p.DisabledNumPredict <= 0 || p.EnabledNumPredict < p.DisabledNumPredict || p.EnabledNumPredict > p.Context {
		return errors.New("enabled reasoning budget must be in [disabled_num_predict, context]")
	}
	if p.Sampling.NumPredict != p.DisabledNumPredict {
		return errors.New("sampling.num_predict must equal disabled_num_predict")
	}
	switch p.TemplateSupport {
	case PromptTemplatePresent:
		if !sha256DigestPattern.MatchString(p.TemplateSHA256) {
			return errors.New("present template support requires template_sha256")
		}
	case PromptTemplateMissing:
		if p.TemplateSHA256 != "" {
			return errors.New("missing template support must omit template_sha256")
		}
	default:
		return errors.New("template_support must be present or missing")
	}
	return validatePromptRenderSampling(p.Sampling, p.Context)
}

func validateReasoningTask(task *ReasoningTaskPlan, plan ReasoningPlan, seen map[string]bool) error {
	task.TaskID = strings.TrimSpace(task.TaskID)
	task.Need = strings.TrimSpace(task.Need)
	task.Family = strings.TrimSpace(task.Family)
	if task.TaskID == "" || seen[task.TaskID] || task.Need == "" || task.Family == "" {
		return errors.New("reasoning task requires unique task_id, need, and family")
	}
	seen[task.TaskID] = true
	if !sha256DigestPattern.MatchString(task.PromptSHA256) || !sha256DigestPattern.MatchString(task.DisabledTokenSHA256) {
		return errors.New("reasoning task requires prompt_sha256 and disabled_token_sha256")
	}
	if task.DisabledTokenCount <= 0 || task.DisabledTokenCount+plan.DisabledNumPredict > plan.Context {
		return errors.New("disabled task tokens exceed context window")
	}
	if plan.TemplateSupport == PromptTemplatePresent {
		if !sha256DigestPattern.MatchString(task.EnabledTokenSHA256) || task.EnabledTokenCount <= 0 ||
			task.EnabledTokenCount+plan.EnabledNumPredict > plan.Context {
			return errors.New("enabled task tokens missing or exceed context window")
		}
	} else if task.EnabledTokenSHA256 != "" || task.EnabledTokenCount != 0 {
		return errors.New("enabled token fields must be empty when template is missing")
	}
	return nil
}

func (p ReasoningPlan) validSeal() bool {
	if p.Schema != ReasoningPlanSchema {
		return false
	}
	rebuilt, err := NewReasoningPlan(p)
	return err == nil && rebuilt.PlanSHA256 == p.PlanSHA256
}

// NewReasoningReport validates a sealed plan and its counterbalanced
// thinking-disabled vs bounded thinking-enabled observations.
func NewReasoningReport(plan ReasoningPlan, observations []ReasoningObservation) (ReasoningReport, error) {
	if !plan.validSeal() {
		return ReasoningReport{}, errors.New("reasoning plan seal is invalid")
	}
	disSum := ReasoningConditionSummary{Condition: ReasoningConditionDisabled}
	enSum := ReasoningConditionSummary{Condition: ReasoningConditionEnabled}
	if plan.TemplateSupport == PromptTemplateMissing {
		if len(observations) != 0 {
			return ReasoningReport{}, errors.New("missing template reasoning plan must record zero observations")
		}
		return ReasoningReport{
			Schema:       ReasoningReportSchema,
			Plan:         plan,
			Observations: []ReasoningObservation{},
			Disabled:     disSum,
			Enabled:      enSum,
			Status:       ReasoningStatusUnsupported,
			Summary:      "thinking-toggle chat template support is unavailable on this endpoint",
		}, nil
	}
	if len(observations) != 2*len(plan.Tasks) {
		return ReasoningReport{}, errors.New("reasoning observations do not match planned cell count")
	}
	cleanObs := make([]ReasoningObservation, len(observations))
	for i, obs := range observations {
		task := plan.Tasks[i/2]
		wantCond := expectedReasoningCondition(task.Order, i%2)
		if err := validateReasoningObservation(obs, task, plan, i+1, wantCond); err != nil {
			return ReasoningReport{}, err
		}
		cleanObs[i] = obs
		accumulateReasoningCell(reasoningTargetSummary(wantCond, &disSum, &enSum), obs)
	}
	paired := summarizePairedReasoning(plan.Tasks, cleanObs)
	return ReasoningReport{
		Schema:       ReasoningReportSchema,
		Plan:         plan,
		Observations: cleanObs,
		Disabled:     disSum,
		Enabled:      enSum,
		Paired:       paired,
		Status:       ReasoningStatusCompleted,
		Summary:      formatReasoningSummary(disSum, enSum, paired),
	}, nil
}

func expectedReasoningCondition(order string, slot int) string {
	if (order == ReasoningOrderDisabledFirst && slot == 0) || (order == ReasoningOrderEnabledFirst && slot == 1) {
		return ReasoningConditionDisabled
	}
	return ReasoningConditionEnabled
}

func validateReasoningObservation(obs ReasoningObservation, task ReasoningTaskPlan, plan ReasoningPlan, orderIdx int, wantCond string) error {
	if obs.TaskID != task.TaskID || obs.Condition != wantCond || obs.OrderIndex != orderIdx {
		return errors.New("reasoning observation violates sealed task or counterbalanced order")
	}
	if obs.VerifierDigest != plan.VerifierDigest {
		return errors.New("reasoning observation verifier digest differs from sealed plan")
	}
	if math.IsNaN(obs.DecodeTPS) || math.IsInf(obs.DecodeTPS, 0) || obs.DecodeTPS < 0 ||
		obs.PredictedTokens < 0 || obs.ThinkingChars < 0 {
		return errors.New("reasoning observation carries invalid numeric metrics")
	}
	if !slices.Contains([]string{"pass", "fail", "inconclusive", "error", "skipped", "unavailable"}, obs.Outcome) {
		return errors.New("invalid reasoning outcome")
	}
	switch obs.ReasoningDisposition {
	case "", "thinking_budget_starvation", "unclosed_thinking_trace", "thinking_loop_degeneracy":
	default:
		return fmt.Errorf("unsupported reasoning_disposition %q", obs.ReasoningDisposition)
	}
	if obs.Outcome == "pass" && obs.ReasoningDisposition != "" {
		return errors.New("passing outcome cannot carry a reasoning failure disposition")
	}
	if (obs.Outcome == "error" || obs.Outcome == "skipped" || obs.Outcome == "unavailable") &&
		(obs.PredictedTokens != 0 || obs.ThinkingChars != 0 || obs.DecodeTPS != 0 || obs.Truncated || obs.ReasoningDisposition != "") {
		return errors.New("non-completed outcome cannot report tokens or failure dispositions")
	}
	if len(obs.Reason) > 256 || strings.ContainsAny(obs.Reason, "\r\n\x00") {
		return errors.New("reasoning reason exceeds bounds or contains control characters")
	}
	return nil
}

func reasoningTargetSummary(cond string, disSum, enSum *ReasoningConditionSummary) *ReasoningConditionSummary {
	if cond == ReasoningConditionEnabled {
		return enSum
	}
	return disSum
}

func accumulateReasoningCell(sum *ReasoningConditionSummary, obs ReasoningObservation) {
	sum.Total++
	sum.TotalPredictedTokens += obs.PredictedTokens
	if obs.Truncated {
		sum.Truncated++
	}
	switch obs.ReasoningDisposition {
	case "thinking_budget_starvation":
		sum.BudgetStarvation++
	case "unclosed_thinking_trace":
		sum.UnclosedTraces++
	case "thinking_loop_degeneracy":
		sum.ThinkingLoops++
	}
	switch obs.Outcome {
	case "pass":
		sum.Passed++
	case "fail":
		sum.Failed++
	case "error", "skipped":
		sum.Errors++
	case "unavailable":
		sum.Unavailable++
	case "inconclusive":
		sum.Inconclusive++
	}
}

func summarizePairedReasoning(tasks []ReasoningTaskPlan, cleanObs []ReasoningObservation) *ReasoningPairedSummary {
	var paired ReasoningPairedSummary
	var tokenDiffs, abDiffs, baDiffs []float64
	for i, task := range tasks {
		dis, en := pairedReasoningPair(cleanObs[2*i], cleanObs[2*i+1])
		if (dis.Outcome != "pass" && dis.Outcome != "fail") || (en.Outcome != "pass" && en.Outcome != "fail") {
			continue
		}
		paired.PairedTasks++
		disPass, enPass := dis.Outcome == "pass", en.Outcome == "pass"
		switch {
		case disPass && enPass:
			paired.BothPass++
		case !disPass && !enPass:
			paired.BothFail++
		case disPass && !enPass:
			paired.DisabledOnlyPass++
			if en.ReasoningDisposition != "" {
				paired.StarvationFlippedToFail++
			}
		default:
			paired.EnabledOnlyPass++
		}
		diff := float64(en.PredictedTokens - dis.PredictedTokens)
		tokenDiffs = append(tokenDiffs, diff)
		if task.Order == ReasoningOrderDisabledFirst {
			abDiffs = append(abDiffs, diff)
		} else {
			baDiffs = append(baDiffs, diff)
		}
	}
	if paired.PairedTasks == 0 {
		return nil
	}
	paired.McNemarPExact, paired.McNemarPMid, paired.McNemarSeparable =
		stats.McNemarExact(paired.DisabledOnlyPass, paired.EnabledOnlyPass)
	attachReasoningTokenStats(&paired, tokenDiffs, abDiffs, baDiffs)
	return &paired
}

func attachReasoningTokenStats(p *ReasoningPairedSummary, diffs, abDiffs, baDiffs []float64) {
	if xo, ok := stats.CrossoverAnalysis(abDiffs, baDiffs); ok {
		p.TokenDeltaCrossover = &xo
	}
	if hl, ok := stats.HodgesLehmann(diffs); ok {
		p.TokenDeltaHodgesLehmannDelta = &hl
	}
	if len(diffs) > 0 {
		permP, sep := stats.ExactPairedPermutation(diffs)
		p.TokenDeltaPermutationP = &permP
		p.TokenDeltaPermutationSep = sep
	}
}

func pairedReasoningPair(a, b ReasoningObservation) (dis, en ReasoningObservation) {
	if a.Condition == ReasoningConditionDisabled {
		return a, b
	}
	return b, a
}

func formatReasoningSummary(disSum, enSum ReasoningConditionSummary, paired *ReasoningPairedSummary) string {
	base := fmt.Sprintf("thinking_disabled=%d/%d passed (%d tokens); thinking_enabled=%d/%d passed (%d tokens)",
		disSum.Passed, disSum.Total, disSum.TotalPredictedTokens,
		enSum.Passed, enSum.Total, enSum.TotalPredictedTokens)
	if paired != nil && paired.StarvationFlippedToFail > 0 {
		return fmt.Sprintf("%s (%d task(s) passed without thinking but failed under bounded thinking due to budget starvation/unclosed/loop trace)",
			base, paired.StarvationFlippedToFail)
	}
	return base
}

// ReplayReasoningReport strictly decodes and rebuilds a saved reasoning report,
// rejecting corrupted plans, duplicate JSON keys, or mismatched summaries.
func ReplayReasoningReport(raw []byte) (ReasoningReport, error) {
	if len(raw) > maxReasoningReportBytes {
		return ReasoningReport{}, fmt.Errorf("reasoning report exceeds %d bytes", maxReasoningReportBytes)
	}
	var saved ReasoningReport
	if err := strictjson.UnmarshalExact(raw, &saved); err != nil {
		return ReasoningReport{}, err
	}
	if saved.Schema != ReasoningReportSchema {
		return ReasoningReport{}, errors.New("unsupported reasoning report schema")
	}
	rebuilt, err := NewReasoningReport(saved.Plan, saved.Observations)
	if err != nil {
		return ReasoningReport{}, err
	}
	if !reflect.DeepEqual(rebuilt, saved) {
		return ReasoningReport{}, errors.New("stored reasoning report disagrees with sealed observations")
	}
	return rebuilt, nil
}
