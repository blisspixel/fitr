package decision

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/record"
)

// ColdPrefillStep is one observed or skipped depth-ladder step supplied to
// decision evaluation (#147).
type ColdPrefillStep struct {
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
	if evidence == nil {
		return unresolvedRequirement(id,
			fmt.Sprintf("no depth-ladder cold-prefill observation at %d tokens", req.TargetTokens),
			[]string{"depth-ladder cold-prefill receipt"}, depthAction(req.TargetTokens))
	}
	if strings.TrimSpace(req.Content) == "real" && evidence.ContentKind != "real" {
		return unresolvedRequirement(id,
			"requirement demands real content, but depth plan used synthetic content",
			[]string{"real-content depth-ladder receipt"}, depthAction(req.TargetTokens))
	}
	for _, step := range evidence.Steps {
		if step.TargetTokens != req.TargetTokens {
			continue
		}
		return evaluateColdPrefillStep(id, req, step)
	}
	return unresolvedRequirement(id,
		fmt.Sprintf("no depth observation recorded at %d tokens", req.TargetTokens),
		[]string{fmt.Sprintf("cold prefill observation at %d tokens", req.TargetTokens)},
		depthAction(req.TargetTokens))
}

func evaluateColdPrefillStep(id string, req ColdPrefillAtRequirement, step ColdPrefillStep) RequirementResult {
	switch step.Outcome {
	case "measured":
		if !step.CacheKnown || step.CachedTokens == nil || *step.CachedTokens != 0 {
			return unresolvedRequirement(id,
				fmt.Sprintf("step at %d tokens did not prove cold uncached prefill", req.TargetTokens),
				[]string{"verified uncached cold prefill receipt"}, depthAction(req.TargetTokens))
		}
		if step.PromptTokens < req.TargetTokens {
			return unresolvedRequirement(id,
				fmt.Sprintf("observed prompt had %d tokens (< requested target %d tokens); target not qualified", step.PromptTokens, req.TargetTokens),
				[]string{fmt.Sprintf("prompt reaching at least %d tokens", req.TargetTokens)}, depthAction(req.TargetTokens))
		}
		observed := step.PrefillSeconds
		if step.PrefillSeconds <= req.MaxSeconds {
			return RequirementResult{
				ID: id, State: RequirementEstablished, Observed: &observed, Unit: analysis.UnitSeconds,
				Reason:       fmt.Sprintf("cold prefill at %d tokens took %.2fs (<= %.2fs)", req.TargetTokens, step.PrefillSeconds, req.MaxSeconds),
				EvidenceRefs: []string{"experiment.depth.cold_prefill_seconds_at"},
			}
		}
		return RequirementResult{
			ID: id, State: RequirementDisproven, Observed: &observed, Unit: analysis.UnitSeconds,
			Reason:       fmt.Sprintf("cold prefill at %d tokens took %.2fs (> %.2fs)", req.TargetTokens, step.PrefillSeconds, req.MaxSeconds),
			EvidenceRefs: []string{"experiment.depth.cold_prefill_seconds_at"},
		}
	case "skipped_projected_over_limit":
		reason := fmt.Sprintf("step at %d tokens skipped as unmeasured (projected cold prefill exceeded limit", req.TargetTokens)
		if step.ProjectedPrefillSeconds != nil {
			reason = fmt.Sprintf("step at %d tokens skipped as unmeasured (projected %.2fs exceeded limit", req.TargetTokens, *step.ProjectedPrefillSeconds)
		}
		if step.Reason != "" {
			reason += ": " + step.Reason
		}
		reason += ")"
		return unresolvedRequirement(id, reason,
			[]string{fmt.Sprintf("measured cold prefill at %d tokens", req.TargetTokens)},
			depthAction(req.TargetTokens))
	default:
		return unresolvedRequirement(id,
			fmt.Sprintf("step at %d tokens did not produce a valid cold prefill (%s)", req.TargetTokens, step.Outcome),
			[]string{fmt.Sprintf("valid cold prefill observation at %d tokens", req.TargetTokens)},
			depthAction(req.TargetTokens))
	}
}

func depthAction(targetTokens int) *Action {
	return &Action{
		Code:       "measure_cold_prefill_depth",
		Experiment: "depth",
		Argv:       []string{"fitr", "experiment", "depth", currentModelPlaceholder, "--targets", strconv.Itoa(targetTokens)},
		Reason:     fmt.Sprintf("measure cold uncached prefill at %d tokens", targetTokens),
	}
}
