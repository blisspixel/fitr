package automation

import (
	"errors"
	"fmt"
	"math"

	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/role"
	"github.com/blisspixel/fitr/internal/stats"
)

const (
	// CurtailmentReceiptSchema identifies a sealed, replayable mid-run
	// exploration curtailment receipt (#184).
	CurtailmentReceiptSchema = "fitr.auto.curtailment.v1"

	// CurtailmentTerminalReason marks an exploration candidate whose required
	// behavioral floor can no longer be reached under any completion of the
	// planned observations (#184). It is not Disproven and carries no rate,
	// confidence interval, or rank.
	CurtailmentTerminalReason = "curtailed"

	// UnrunCurtailedStatus names unrun checks after a certain exploration stop.
	// Unrun checks are never scored as model-quality FAIL.
	UnrunCurtailedStatus = "curtailed_unrun"
)

// CurtailmentReceipt binds a certain mid-run exploration stop to the plan's
// declared requirement floor so journal replay can deterministically re-verify
// that no completion of the remaining planned checks could clear the floor.
type CurtailmentReceipt struct {
	Schema             string  `json:"schema"`
	RequirementID      string  `json:"requirement_id"`
	Need               string  `json:"need"`
	ObservedPasses     int     `json:"observed_passes"`
	ObservedTotal      int     `json:"observed_total"`
	PlannedTotal       int     `json:"planned_total"`
	RequiredMinimum    float64 `json:"required_minimum"`
	OptimisticWilsonLo float64 `json:"optimistic_wilson_lo"`
	TerminalReason     string  `json:"terminal_reason"`
	UnrunStatus        string  `json:"unrun_status"`
}

// NewCurtailmentReceipt builds and verifies a curtailment receipt against spec
// for an active exploration candidate. It refuses whenever any completion of
// remaining planned observations could still clear the declared minimum rate.
func NewCurtailmentReceipt(
	spec role.Spec, requirementID string, observedPasses, observedTotal, plannedTotal int,
) (CurtailmentReceipt, error) {
	if err := spec.Validate(); err != nil {
		return CurtailmentReceipt{}, err
	}
	req, err := findRateRequirement(spec, requirementID)
	if err != nil {
		return CurtailmentReceipt{}, err
	}
	assessment, err := AssessExplorationCurtailment(
		"exploration", observedPasses, observedTotal, plannedTotal, *req.Behavior.MinimumRate,
	)
	if err != nil {
		return CurtailmentReceipt{}, err
	}
	if assessment.CanQualify {
		return CurtailmentReceipt{}, errors.New("candidate can still clear the required rate floor; curtailment is not permitted")
	}
	return CurtailmentReceipt{
		Schema:             CurtailmentReceiptSchema,
		RequirementID:      req.ID,
		Need:               req.Behavior.Need,
		ObservedPasses:     observedPasses,
		ObservedTotal:      observedTotal,
		PlannedTotal:       plannedTotal,
		RequiredMinimum:    *req.Behavior.MinimumRate,
		OptimisticWilsonLo: assessment.OptimisticWilsonLo,
		TerminalReason:     assessment.TerminalReason,
		UnrunStatus:        assessment.UnrunStatus,
	}, nil
}

// ValidateForPlan re-verifies this receipt against the sealed session plan
// during journal replay so tampered counts, floors, or ceilings fail closed.
func (r CurtailmentReceipt) ValidateForPlan(plan Plan) error {
	if r.Schema != CurtailmentReceiptSchema ||
		r.TerminalReason != CurtailmentTerminalReason ||
		r.UnrunStatus != UnrunCurtailedStatus {
		return errors.New("invalid exploration curtailment receipt schema or terminal status")
	}
	req, err := findRateRequirement(plan.Spec, r.RequirementID)
	if err != nil {
		return err
	}
	if req.Behavior.Need != r.Need || *req.Behavior.MinimumRate != r.RequiredMinimum {
		return errors.New("curtailment requirement need or floor disagrees with the sealed role spec")
	}
	assessment, err := AssessExplorationCurtailment(
		"exploration", r.ObservedPasses, r.ObservedTotal, r.PlannedTotal, r.RequiredMinimum,
	)
	if err != nil {
		return err
	}
	if assessment.CanQualify || assessment.OptimisticWilsonLo != r.OptimisticWilsonLo {
		return errors.New("curtailment arithmetic does not prove infeasibility under the sealed floor")
	}
	return nil
}

func findRateRequirement(spec role.Spec, requirementID string) (decision.Requirement, error) {
	for _, req := range spec.Decision.Requirements {
		if req.ID == requirementID {
			if req.Behavior == nil || req.Behavior.MinimumRate == nil {
				return decision.Requirement{}, errors.New("curtailment requires a behavior requirement with an explicit minimum_rate floor")
			}
			return req, nil
		}
	}
	return decision.Requirement{}, fmt.Errorf("curtailment requirement %q not found in sealed role spec", requirementID)
}

// CurtailmentAssessment is the deterministic, replayable feasibility check for
// an exploration candidate mid-run.
type CurtailmentAssessment struct {
	CanQualify         bool    `json:"can_qualify"`
	TerminalReason     string  `json:"terminal_reason,omitempty"`
	OptimisticWilsonLo float64 `json:"optimistic_wilson_lo"`
	RequiredMinimum    float64 `json:"required_minimum"`
	ObservedPasses     int     `json:"observed_passes"`
	ObservedTotal      int     `json:"observed_total"`
	Remaining          int     `json:"remaining"`
	PlannedTotal       int     `json:"planned_total"`
	UnrunStatus        string  `json:"unrun_status,omitempty"`
	Reason             string  `json:"reason,omitempty"`
}

// AssessExplorationCurtailment checks whether an exploration candidate can
// still clear requiredMinRate under the optimistic all-pass completion of its
// remaining planned observations using the ordinary plain-Wilson lower bound.
//
// Because both ClusteredWilson and ClusteredWilsonFixedRho are never narrower
// than the plain Wilson bound, an optimistic plain-Wilson lower bound below
// requiredMinRate guarantees that no completion of the remaining observations
// can establish the requirement. Confirmation runs are strictly excluded.
func AssessExplorationCurtailment(
	phase string, observedPasses, observedTotal, plannedTotal int, requiredMinRate float64,
) (CurtailmentAssessment, error) {
	if phase != "exploration" {
		return CurtailmentAssessment{}, errors.New("certain curtailment is permitted only during exploration, never during confirmation")
	}
	if observedTotal == 0 || observedTotal == plannedTotal {
		return CurtailmentAssessment{}, errors.New("curtailment requires a started, incomplete exploration battery")
	}
	if plannedTotal <= 0 || observedTotal < 0 || observedPasses < 0 ||
		observedPasses > observedTotal || observedTotal > plannedTotal {
		return CurtailmentAssessment{}, errors.New("invalid observed/planned counts for curtailment assessment")
	}
	if math.IsNaN(requiredMinRate) || math.IsInf(requiredMinRate, 0) || requiredMinRate <= 0 || requiredMinRate > 1 {
		return CurtailmentAssessment{}, errors.New("required minimum rate must be in (0, 1]")
	}
	remaining := plannedTotal - observedTotal
	bestCasePasses := observedPasses + remaining
	ceilLo := stats.Wilson(bestCasePasses, plannedTotal).Lo
	out := CurtailmentAssessment{
		CanQualify:         true,
		OptimisticWilsonLo: ceilLo,
		RequiredMinimum:    requiredMinRate,
		ObservedPasses:     observedPasses,
		ObservedTotal:      observedTotal,
		Remaining:          remaining,
		PlannedTotal:       plannedTotal,
	}
	if ceilLo < requiredMinRate {
		out.CanQualify = false
		out.TerminalReason = CurtailmentTerminalReason
		out.UnrunStatus = UnrunCurtailedStatus
		out.Reason = fmt.Sprintf(
			"even if all %d remaining observations pass (%d/%d), plain-Wilson lower bound %.4f remains below required floor %.4f",
			remaining, bestCasePasses, plannedTotal, ceilLo, requiredMinRate,
		)
	}
	return out, nil
}
