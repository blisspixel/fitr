package decision

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/record"
)

// ColdPrefillStep is one observed or skipped depth-ladder step supplied to
// decision evaluation (#147).
type ColdPrefillStep struct {
	Paged                   bool     `json:"paged,omitempty"`
	TargetTokens            int      `json:"target_tokens"`
	Outcome                 string   `json:"outcome"`
	PromptTokens            int      `json:"prompt_tokens,omitempty"`
	PrefillSeconds          float64  `json:"prefill_seconds,omitempty"`
	CacheKnown              bool     `json:"cache_known,omitempty"`
	CachedTokens            *int     `json:"cached_tokens,omitempty"`
	ProjectedPrefillSeconds *float64 `json:"projected_prefill_seconds,omitempty"`
	Reason                  string   `json:"reason,omitempty"`
}

// ColdPrefillEvidence supplies depth-ladder observations to decision evaluation.
type ColdPrefillEvidence struct {
	ContentKind string            `json:"content_kind"` // "real" | "synthetic"
	Steps       []ColdPrefillStep `json:"steps"`
}

func (r ColdPrefillAtRequirement) validate() error {
	if r.TargetTokens <= 0 {
		return errors.New("cold_prefill_seconds_at target_tokens must be positive")
	}
	if !finite(r.MaxSeconds) || r.MaxSeconds <= 0 {
		return errors.New("cold_prefill_seconds_at max_seconds must be finite and positive")
	}
	switch strings.TrimSpace(r.Content) {
	case "", "any", "real":
		return nil
	default:
		return fmt.Errorf("unsupported cold_prefill_seconds_at content %q", r.Content)
	}
}

// EvaluateWithColdPrefill evaluates a decision spec against one sealed result
// and an optional depth-ladder cold-prefill receipt (#147).
func EvaluateWithColdPrefill(result *record.Record, spec DecisionSpec, evidence *ColdPrefillEvidence) (Evaluation, error) {
	if err := spec.Validate(); err != nil {
		return Evaluation{}, fmt.Errorf("evaluate decision: %w", err)
	}
	report, err := analysis.FromRecord(result)
	if err != nil {
		return Evaluation{}, fmt.Errorf("evaluate decision: %w", err)
	}
	specDigest, err := digest("fitr.decision.spec.v1", spec)
	if err != nil {
		return Evaluation{}, fmt.Errorf("evaluate decision: hash spec: %w", err)
	}
	subject, err := configurationFrom(result, report)
	if err != nil {
		return Evaluation{}, fmt.Errorf("evaluate decision: configuration: %w", err)
	}
	evaluation := evaluateValidatedWithDepth(result, report, subject, spec, evidence)
	evaluation.SpecSHA256 = specDigest
	return evaluation, nil
}

// EvaluateColdPrefillRequirement evaluates one cold_prefill_seconds_at
// requirement against optional depth-ladder evidence. Projected skips,
// under-target prompts, cached steps, and synthetic plans when real content is
// required all remain unresolved (never disproven or established).
func EvaluateColdPrefillRequirement(id string, req ColdPrefillAtRequirement, evidence *ColdPrefillEvidence) RequirementResult {
	if err := req.validate(); err != nil {
		return unresolvedRequirement(id, err.Error(), []string{"valid cold prefill requirement"}, nil)
	}
	if evidence == nil {
		return unresolvedDepth(id, req.TargetTokens,
			fmt.Sprintf("no depth-ladder cold-prefill observation at %d tokens", req.TargetTokens),
			"depth-ladder cold-prefill receipt")
	}
	if evidence.ContentKind != "real" && evidence.ContentKind != "synthetic" {
		return unresolvedDepth(id, req.TargetTokens,
			"depth content kind is missing or invalid", "known depth content kind")
	}
	if strings.TrimSpace(req.Content) == "real" && evidence.ContentKind != "real" {
		return unresolvedDepth(id, req.TargetTokens,
			"requirement demands real content, but depth plan used synthetic content", "real-content depth-ladder receipt")
	}
	var match *ColdPrefillStep
	for i, step := range evidence.Steps {
		if step.TargetTokens != req.TargetTokens {
			continue
		}
		if match != nil {
			return unresolvedDepth(id, req.TargetTokens,
				"duplicate depth observations for one target", "one observation per target")
		}
		match = &evidence.Steps[i]
	}
	if match != nil {
		return evaluateColdPrefillStep(id, req, *match)
	}
	return unresolvedDepth(id, req.TargetTokens,
		fmt.Sprintf("no depth observation recorded at %d tokens", req.TargetTokens),
		fmt.Sprintf("cold prefill observation at %d tokens", req.TargetTokens))
}

func evaluateColdPrefillStep(id string, req ColdPrefillAtRequirement, step ColdPrefillStep) RequirementResult {
	switch step.Outcome {
	case "measured":
		if !step.CacheKnown || step.CachedTokens == nil || *step.CachedTokens != 0 {
			return unresolvedDepth(id, req.TargetTokens,
				fmt.Sprintf("step at %d tokens did not prove cold uncached prefill", req.TargetTokens),
				"verified uncached cold prefill receipt")
		}
		if step.PromptTokens < req.TargetTokens {
			return unresolvedDepth(id, req.TargetTokens,
				fmt.Sprintf("observed prompt had %d tokens (< requested target %d tokens); target not qualified", step.PromptTokens, req.TargetTokens),
				fmt.Sprintf("prompt reaching at least %d tokens", req.TargetTokens))
		}
		if !finite(step.PrefillSeconds) || step.PrefillSeconds <= 0 {
			return unresolvedDepth(id, req.TargetTokens,
				"cold prefill duration is missing or invalid", "positive finite duration in seconds")
		}
		state, relation := RequirementEstablished, "<="
		if step.PrefillSeconds > req.MaxSeconds {
			state, relation = RequirementDisproven, ">"
		}
		observed := step.PrefillSeconds
		// Use shortest round-trip precision near a boundary where a
		// seven-significant-digit display could make unequal times look equal.
		format := "cold prefill at %d tokens took %.7gs (%s %.7gs)"
		if math.Abs(observed-req.MaxSeconds) <= req.MaxSeconds*1e-6 {
			format = "cold prefill at %d tokens took %gs (%s %gs)"
		}
		reason := fmt.Sprintf(format, req.TargetTokens, observed, relation, req.MaxSeconds)
		if step.Paged {
			reason += ". A paging signal was observed. Timing alone cannot establish clean fit."
		}
		return RequirementResult{
			ID: id, State: state, Observed: &observed, Unit: analysis.UnitSeconds,
			Reason:       reason,
			EvidenceRefs: []string{"experiment.depth.cold_prefill_seconds_at"},
		}
	case "skipped_projected_over_limit":
		reason := fmt.Sprintf("step at %d tokens skipped as unmeasured (projected cold prefill exceeded limit", req.TargetTokens)
		if v := step.ProjectedPrefillSeconds; v != nil && finite(*v) && *v > 0 {
			reason = fmt.Sprintf("step at %d tokens skipped as unmeasured (projected %.2fs exceeded limit", req.TargetTokens, *step.ProjectedPrefillSeconds)
		}
		if step.Reason != "" {
			reason += ": " + step.Reason
		}
		reason += ")"
		return unresolvedDepth(id, req.TargetTokens,
			reason, fmt.Sprintf("measured cold prefill at %d tokens", req.TargetTokens))
	default:
		return unresolvedDepth(id, req.TargetTokens,
			fmt.Sprintf("step at %d tokens did not produce a valid cold prefill (%s)", req.TargetTokens, step.Outcome), fmt.Sprintf("valid cold prefill observation at %d tokens", req.TargetTokens))
	}
}

func unresolvedDepth(id string, targetTokens int, reason, missing string) RequirementResult {
	return unresolvedRequirement(id, reason, []string{missing}, depthAction(targetTokens))
}

func depthAction(targetTokens int) *Action {
	return &Action{
		Code:       "measure_cold_prefill_depth",
		Experiment: "depth",
		Argv:       []string{"fitr", "experiment", "depth", currentModelPlaceholder, "--targets", strconv.Itoa(targetTokens)},
		Reason:     fmt.Sprintf("measure cold uncached prefill at %d tokens", targetTokens),
	}
}

// DepthEvaluation is local timing evidence with no cross-run identity join.
type DepthEvaluation struct {
	State            EvaluationState     `json:"state"`
	PlanSHA256       string              `json:"plan_sha256"`
	CompletionSHA256 string              `json:"completion_sha256"`
	SpecSHA256       string              `json:"spec_sha256"`
	Requirements     []RequirementResult `json:"requirements"`
}

// EvaluateDepthOnly excludes unrelated policies whose support needs a battery.
func EvaluateDepthOnly(spec DecisionSpec, evidence ColdPrefillEvidence) (DepthEvaluation, error) {
	if err := spec.Validate(); err != nil {
		return DepthEvaluation{}, err
	}
	if spec.Evidence != EvidenceDecide || spec.Objective != nil || spec.Reasoning != nil || spec.Confirmation != (ConfirmationPolicy{}) || spec.Fallback != (FallbackPolicy{}) {
		return DepthEvaluation{}, errors.New("standalone prefill supports only decide-level requirements without other policies")
	}
	hash, err := digest(SpecSchema, spec)
	if err != nil {
		return DepthEvaluation{}, err
	}
	result := DepthEvaluation{SpecSHA256: hash}
	for _, req := range spec.Requirements {
		if req.ColdPrefillSecondsAt == nil {
			return DepthEvaluation{}, errors.New("another requirement needs separate evidence")
		}
		result.Requirements = append(result.Requirements, EvaluateColdPrefillRequirement(req.ID, *req.ColdPrefillSecondsAt, &evidence))
	}
	result.State = aggregateState(result.Requirements)
	return result, nil
}
