package automation

import (
	"errors"
	"fmt"
	"math"

	"github.com/blisspixel/fitr/internal/stats"
)

const (
	// CurtailmentTerminalReason marks an exploration candidate whose required
	// behavioral floor can no longer be reached under any completion of the
	// planned observations (#184). It is not Disproven and carries no rate,
	// confidence interval, or rank.
	CurtailmentTerminalReason = "curtailed"

	// UnrunCurtailedStatus names unrun checks after a certain exploration stop.
	// Unrun checks are never scored as model-quality FAIL.
	UnrunCurtailedStatus = "curtailed_unrun"
)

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
