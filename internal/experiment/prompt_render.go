package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	randv2 "math/rand/v2"
	"reflect"
	"slices"
	"strings"

	"github.com/blisspixel/fitr/internal/stats"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	PromptRenderPlanSchema     = "fitr.experiment.prompt-render.plan.v1"
	PromptRenderReportSchema   = "fitr.experiment.prompt-render.report.v1"
	PromptConditionPlain       = "plain"
	PromptConditionChat        = "chat_template"
	PromptOrderPlainFirst      = "plain_first"
	PromptOrderChatFirst       = "chat_first"
	PromptThinkingDisabled     = "disabled"
	PromptThinkingEnabled      = "enabled"
	PromptThinkingDefault      = "default"
	PromptTemplatePresent      = "present"
	PromptTemplateMissing      = "missing"
	maxPromptRenderTasks       = 64
	maxPromptRenderReportBytes = 1 << 20
)

type PromptRenderSampling struct {
	Temperature   float64 `json:"temperature"`
	TopK          int     `json:"top_k"`
	Seed          int     `json:"seed"`
	RepeatPenalty float64 `json:"repeat_penalty"`
	NumPredict    int     `json:"num_predict"`
}

type PromptRenderTaskPlan struct {
	TaskID           string `json:"task_id"`
	PromptSHA256     string `json:"prompt_sha256"`
	PlainTokenSHA256 string `json:"plain_token_sha256"`
	PlainTokenCount  int    `json:"plain_token_count"`
	ChatTokenSHA256  string `json:"chat_token_sha256,omitempty"`
	ChatTokenCount   int    `json:"chat_token_count,omitempty"`
	Order            string `json:"order"`
}

type PromptRenderPlan struct {
	Schema            string                 `json:"schema"`
	PlanSHA256        string                 `json:"plan_sha256"`
	ExploratoryOnly   bool                   `json:"exploratory_only"`
	ServerBuildSHA256 string                 `json:"server_build_sha256"`
	ArtifactDigest    string                 `json:"artifact_digest"`
	Context           int                    `json:"context"`
	Thinking          string                 `json:"thinking"`
	TemplateSupport   string                 `json:"template_support"`
	TemplateSHA256    string                 `json:"template_sha256,omitempty"`
	Sampling          PromptRenderSampling   `json:"sampling"`
	VerifierDigest    string                 `json:"verifier_digest"`
	Seed              uint64                 `json:"seed"`
	Tasks             []PromptRenderTaskPlan `json:"tasks"`
}

type PromptRenderObservation struct {
	TaskID                string `json:"task_id"`
	Condition             string `json:"condition"`
	OrderIndex            int    `json:"order_index"`
	PromptTokens          int    `json:"prompt_tokens"`
	PredictedTokens       int    `json:"predicted_tokens"`
	CacheKnown            bool   `json:"cache_known"`
	CachedTokens          int    `json:"cached_tokens"`
	Truncated             bool   `json:"truncated"`
	StopType              string `json:"stop_type"`
	OutputBudgetExhausted bool   `json:"output_budget_exhausted"`
	Outcome               string `json:"outcome"`
	VerifierDigest        string `json:"verifier_digest"`
	Reason                string `json:"reason,omitempty"`
}

type PromptRenderConditionSummary struct {
	Condition            string `json:"condition"`
	Passed               int    `json:"passed"`
	Failed               int    `json:"failed"`
	OutputLimitExhausted int    `json:"output_limit_exhausted"`
	CacheContaminated    int    `json:"cache_contaminated"`
	Inconclusive         int    `json:"inconclusive"`
	Errors               int    `json:"errors"`
	Skipped              int    `json:"skipped"`
	Unavailable          int    `json:"unavailable"`
}

type PromptRenderPairedSummary struct {
	PairedTasks        int     `json:"paired_tasks"`
	BothPass           int     `json:"both_pass"`
	BothFail           int     `json:"both_fail"`
	PlainOnlyPass      int     `json:"plain_only_pass"`
	ChatOnlyPass       int     `json:"chat_only_pass"`
	McNemarPExact      float64 `json:"mcnemar_p_exact"`
	McNemarPMid        float64 `json:"mcnemar_p_mid"`
	McNemarSeparable   bool    `json:"mcnemar_separable"`
	OrderAsymmetryNote string  `json:"order_asymmetry_note,omitempty"`
}

type PromptRenderReport struct {
	Schema        string                       `json:"schema"`
	Plan          PromptRenderPlan             `json:"plan"`
	Observations  []PromptRenderObservation    `json:"observations"`
	Plain         PromptRenderConditionSummary `json:"plain"`
	ChatTemplate  PromptRenderConditionSummary `json:"chat_template"`
	Paired        *PromptRenderPairedSummary   `json:"paired,omitempty"`
	PreferredMode string                       `json:"preferred_mode"`
	Summary       string                       `json:"summary"`
}

// SealTokensSHA256 returns the SHA-256 digest of an integer token sequence
// without storing reversible token IDs.
func SealTokensSHA256(ids []int) string {
	h := sha256.New()
	for _, id := range ids {
		fmt.Fprintf(h, "%d,", id)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// NewPromptRenderPlan seals a counterbalanced exploratory plain-completion vs.
// chat-template coding plan (#220) without persisting prompts, templates, or
// raw token IDs.
func NewPromptRenderPlan(input PromptRenderPlan) (PromptRenderPlan, error) {
	if err := validatePromptRenderHeader(&input); err != nil {
		return PromptRenderPlan{}, err
	}
	if len(input.Tasks) == 0 || len(input.Tasks) > maxPromptRenderTasks {
		return PromptRenderPlan{}, fmt.Errorf("prompt-render plan requires 1 to %d tasks", maxPromptRenderTasks)
	}
	orders := counterbalancePromptOrders(len(input.Tasks), input.Seed)
	tasks := make([]PromptRenderTaskPlan, len(input.Tasks))
	seen := make(map[string]bool, len(input.Tasks))
	for i, task := range input.Tasks {
		if err := validatePromptRenderTask(&task, input, seen); err != nil {
			return PromptRenderPlan{}, err
		}
		if task.Order == "" {
			task.Order = orders[i]
		} else if task.Order != orders[i] {
			return PromptRenderPlan{}, errors.New("prompt-render task order disagrees with sealed seed")
		}
		tasks[i] = task
	}
	plan := input
	plan.Schema = PromptRenderPlanSchema
	plan.PlanSHA256 = ""
	plan.Tasks = tasks
	digest, err := factorDigest("prompt_render_plan", plan)
	if err != nil {
		return PromptRenderPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func validatePromptRenderHeader(p *PromptRenderPlan) error {
	if !p.ExploratoryOnly {
		return errors.New("prompt-render v1 plans must stay exploratory_only=true")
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
	switch p.Thinking {
	case PromptThinkingDisabled, PromptThinkingEnabled, PromptThinkingDefault:
	default:
		return errors.New("thinking must be disabled, enabled, or default")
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

func validatePromptRenderSampling(s PromptRenderSampling, ctx int) error {
	if s.NumPredict <= 0 || s.NumPredict > ctx {
		return errors.New("sampling.num_predict must be in [1, context]")
	}
	if math.IsNaN(s.Temperature) || math.IsInf(s.Temperature, 0) || s.Temperature < 0 {
		return errors.New("invalid sampling.temperature")
	}
	if s.TopK < 0 {
		return errors.New("invalid sampling.top_k")
	}
	if math.IsNaN(s.RepeatPenalty) || math.IsInf(s.RepeatPenalty, 0) || s.RepeatPenalty <= 0 {
		return errors.New("invalid sampling.repeat_penalty")
	}
	return nil
}

func validatePromptRenderTask(task *PromptRenderTaskPlan, plan PromptRenderPlan, seen map[string]bool) error {
	task.TaskID = strings.TrimSpace(task.TaskID)
	if task.TaskID == "" || seen[task.TaskID] {
		return errors.New("task_id must be non-empty and unique")
	}
	seen[task.TaskID] = true
	if !sha256DigestPattern.MatchString(task.PromptSHA256) || !sha256DigestPattern.MatchString(task.PlainTokenSHA256) {
		return errors.New("task requires prompt_sha256 and plain_token_sha256")
	}
	if task.PlainTokenCount <= 0 || task.PlainTokenCount > plan.Context {
		return errors.New("plain_token_count must be positive and within context")
	}
	if plan.TemplateSupport == PromptTemplatePresent {
		if !sha256DigestPattern.MatchString(task.ChatTokenSHA256) || task.ChatTokenCount <= 0 || task.ChatTokenCount > plan.Context {
			return errors.New("chat_token_sha256 and bounded chat_token_count are required when template is present")
		}
	} else if task.ChatTokenSHA256 != "" || task.ChatTokenCount != 0 {
		return errors.New("chat token fields must be empty when template is missing")
	}
	return nil
}

func counterbalancePromptOrders(n int, seed uint64) []string {
	return counterbalanceOrders(n, seed, PromptOrderPlainFirst, PromptOrderChatFirst)
}

func counterbalanceOrders(n int, seed uint64, first, second string) []string {
	orders := make([]string, n)
	if n == 1 {
		if seed%2 == 0 {
			orders[0] = first
		} else {
			orders[0] = second
		}
		return orders
	}
	for i := range n {
		if i < n/2 {
			orders[i] = first
		} else {
			orders[i] = second
		}
	}
	if n%2 == 1 && seed%2 == 1 {
		orders[n/2] = first
	}
	rng := randv2.New(randv2.NewPCG(seed, 0x9E3779B97F4A7C15))
	rng.Shuffle(len(orders), func(i, j int) { orders[i], orders[j] = orders[j], orders[i] })
	return orders
}

func (p PromptRenderPlan) validSeal() bool {
	if p.Schema != PromptRenderPlanSchema {
		return false
	}
	rebuilt, err := NewPromptRenderPlan(p)
	return err == nil && rebuilt.PlanSHA256 == p.PlanSHA256
}

// AnalyzePromptRender validates sealed plan invariants, exact cell ordering,
// prompt token counts, cache contamination, and output budget exhaustion,
// keeping non-binary and contaminated cells outside the pass denominator.
func AnalyzePromptRender(plan PromptRenderPlan, observations []PromptRenderObservation) (PromptRenderReport, error) {
	if !plan.validSeal() {
		return PromptRenderReport{}, errors.New("prompt-render plan seal is invalid")
	}
	if len(observations) != 2*len(plan.Tasks) {
		return PromptRenderReport{}, errors.New("prompt-render observations do not match planned cell count")
	}
	plainSum := PromptRenderConditionSummary{Condition: PromptConditionPlain}
	chatSum := PromptRenderConditionSummary{Condition: PromptConditionChat}
	cleanObs := make([]PromptRenderObservation, len(observations))
	for i, obs := range observations {
		task := plan.Tasks[i/2]
		wantCond := expectedCellCondition(task.Order, i%2)
		if err := validatePromptRenderObservation(obs, task, plan, i+1, wantCond); err != nil {
			return PromptRenderReport{}, err
		}
		cleanObs[i] = obs
		target := &plainSum
		if wantCond == PromptConditionChat {
			target = &chatSum
		}
		accumulatePromptRenderCell(target, obs)
	}
	paired := summarizePairedPromptRender(plan.Tasks, cleanObs)
	return PromptRenderReport{
		Schema:        PromptRenderReportSchema,
		Plan:          plan,
		Observations:  cleanObs,
		Plain:         plainSum,
		ChatTemplate:  chatSum,
		Paired:        paired,
		PreferredMode: "unresolved_exploratory",
		Summary: fmt.Sprintf(
			"exploratory plain=%d/%d chat_template=%d/%d (limit_exhausted=%d/%d contaminated=%d/%d); single-cell exploratory evidence cannot rank modes or models without fresh confirmation",
			plainSum.Passed, plainSum.Passed+plainSum.Failed,
			chatSum.Passed, chatSum.Passed+chatSum.Failed,
			plainSum.OutputLimitExhausted, chatSum.OutputLimitExhausted,
			plainSum.CacheContaminated, chatSum.CacheContaminated,
		),
	}, nil
}

func summarizePairedPromptRender(tasks []PromptRenderTaskPlan, cleanObs []PromptRenderObservation) *PromptRenderPairedSummary {
	var p PromptRenderPairedSummary
	var pfPlain, pfChat, cfPlain, cfChat int
	for i, task := range tasks {
		plainObs, chatObs := pairedCellPair(cleanObs[2*i], cleanObs[2*i+1])
		plainPass, okPlain := cleanBinaryOutcome(plainObs)
		chatPass, okChat := cleanBinaryOutcome(chatObs)
		if !okPlain || !okChat {
			continue
		}
		p.PairedTasks++
		switch {
		case plainPass && chatPass:
			p.BothPass++
		case !plainPass && !chatPass:
			p.BothFail++
		case plainPass && !chatPass:
			p.PlainOnlyPass++
			if task.Order == PromptOrderPlainFirst {
				pfPlain++
			} else {
				cfPlain++
			}
		default:
			p.ChatOnlyPass++
			if task.Order == PromptOrderPlainFirst {
				pfChat++
			} else {
				cfChat++
			}
		}
	}
	if p.PairedTasks == 0 {
		return nil
	}
	p.McNemarPExact, p.McNemarPMid, p.McNemarSeparable = stats.McNemarExact(p.PlainOnlyPass, p.ChatOnlyPass)
	pfNet := pfChat - pfPlain
	cfNet := cfChat - cfPlain
	if (pfNet > 0 && cfNet < 0) || (pfNet < 0 && cfNet > 0) {
		p.OrderAsymmetryNote = "discordant wins reversed direction between plain_first and chat_first task orders"
	}
	return &p
}

func pairedCellPair(a, b PromptRenderObservation) (plainObs, chatObs PromptRenderObservation) {
	if a.Condition == PromptConditionPlain {
		return a, b
	}
	return b, a
}

func cleanBinaryOutcome(o PromptRenderObservation) (pass, ok bool) {
	if (o.Outcome != "pass" && o.Outcome != "fail") || !o.CacheKnown || o.CachedTokens > 0 {
		return false, false
	}
	return o.Outcome == "pass", true
}

func expectedCellCondition(order string, slot int) string {
	if (order == PromptOrderPlainFirst && slot == 0) || (order == PromptOrderChatFirst && slot == 1) {
		return PromptConditionPlain
	}
	return PromptConditionChat
}

func validatePromptRenderObservation(obs PromptRenderObservation, task PromptRenderTaskPlan, plan PromptRenderPlan, orderIdx int, wantCond string) error {
	if obs.TaskID != task.TaskID || obs.Condition != wantCond || obs.OrderIndex != orderIdx {
		return errors.New("prompt-render observation violates sealed task or counterbalanced order")
	}
	if obs.VerifierDigest != plan.VerifierDigest {
		return errors.New("prompt-render observation verifier digest differs from sealed plan")
	}
	if !slices.Contains([]string{"eos", "stop", "limit", "word", "unknown", "none"}, obs.StopType) {
		return errors.New("invalid prompt-render stop_type")
	}
	if !slices.Contains([]string{"pass", "fail", "inconclusive", "error", "skipped", "unavailable"}, obs.Outcome) {
		return errors.New("invalid prompt-render outcome")
	}
	if obs.OutputBudgetExhausted != (obs.StopType == "limit") {
		return errors.New("output_budget_exhausted disagrees with stop_type")
	}
	if obs.PromptTokens < 0 || obs.PredictedTokens < 0 || obs.CachedTokens < 0 || obs.CachedTokens > obs.PromptTokens {
		return errors.New("prompt-render token counts are out of range")
	}
	if wantCond == PromptConditionChat && plan.TemplateSupport == PromptTemplateMissing {
		if obs.Outcome != "unavailable" || obs.PromptTokens != 0 || obs.PredictedTokens != 0 || obs.CacheKnown || obs.CachedTokens != 0 || obs.Truncated {
			return errors.New("missing chat template must record unavailable without inference metrics")
		}
		return nil
	}
	wantPromptTokens := task.PlainTokenCount
	if wantCond == PromptConditionChat {
		wantPromptTokens = task.ChatTokenCount
	}
	if (obs.Outcome == "pass" || obs.Outcome == "fail") && !obs.Truncated && obs.PromptTokens != wantPromptTokens {
		return errors.New("prompt-render prompt token count differs from sealed input tokens")
	}
	return nil
}

func accumulatePromptRenderCell(sum *PromptRenderConditionSummary, obs PromptRenderObservation) {
	if obs.OutputBudgetExhausted {
		sum.OutputLimitExhausted++
	}
	if (obs.Outcome == "pass" || obs.Outcome == "fail") && (!obs.CacheKnown || obs.CachedTokens > 0) {
		sum.CacheContaminated++
		sum.Inconclusive++
		return
	}
	switch obs.Outcome {
	case "pass":
		sum.Passed++
	case "fail":
		sum.Failed++
	case "inconclusive":
		sum.Inconclusive++
	case "error":
		sum.Errors++
	case "skipped":
		sum.Skipped++
	case "unavailable":
		sum.Unavailable++
	}
}

// ReplayPromptRender strictly decodes and re-derives a saved prompt-render
// report, rejecting any tampered or contradictory evidence.
func ReplayPromptRender(raw []byte) (PromptRenderReport, error) {
	if len(raw) > maxPromptRenderReportBytes {
		return PromptRenderReport{}, fmt.Errorf("prompt-render report exceeds %d bytes", maxPromptRenderReportBytes)
	}
	var saved PromptRenderReport
	if err := strictjson.UnmarshalExact(raw, &saved); err != nil {
		return PromptRenderReport{}, err
	}
	if saved.Schema != PromptRenderReportSchema {
		return PromptRenderReport{}, errors.New("unsupported prompt-render report schema")
	}
	rebuilt, err := AnalyzePromptRender(saved.Plan, saved.Observations)
	if err != nil {
		return PromptRenderReport{}, err
	}
	if !reflect.DeepEqual(rebuilt, saved) {
		return PromptRenderReport{}, errors.New("stored prompt-render report disagrees with sealed observations")
	}
	return rebuilt, nil
}
