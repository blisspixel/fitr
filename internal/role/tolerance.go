package role

import (
	"fmt"
	"math"
)

const (
	weightToleranceEpsilon     = 1e-12
	defaultWeightSensitivity   = 0.2
	weightToleranceRoundDigits = 6
)

type WeightToleranceState string

const (
	WeightToleranceGuaranteed          WeightToleranceState = "guaranteed_below_threshold"
	WeightToleranceNoBaselineGuarantee WeightToleranceState = "no_baseline_guarantee"
	WeightToleranceInsufficient        WeightToleranceState = "insufficient_evidence"
)

// WeightTolerance explains how far preference weights may perturb simultaneously
// before a candidate loses its guaranteed lead across measured metric bounds.
// It is an explanation of the existing comparator, never new verdict logic,
// a joint confidence interval, a probability, or an adoption trigger.
type WeightTolerance struct {
	State                  WeightToleranceState `json:"state"`
	Threshold              *float64             `json:"threshold,omitempty"`
	CheckedSensitivity     float64              `json:"checked_sensitivity"`
	SurvivesSensitivity    bool                 `json:"survives_checked_sensitivity"`
	LimitingCandidateID    string               `json:"limiting_candidate_id,omitempty"`
	LimitingCandidateModel string               `json:"limiting_candidate_model,omitempty"`
	Summary                string               `json:"summary"`
}

// PairwiseWeightTolerance records the exact perturbation tolerance for one
// ordered pair of eligible comparable candidates (candidate vs other).
type PairwiseWeightTolerance struct {
	CandidateID    string          `json:"candidate_id"`
	CandidateModel string          `json:"candidate_model,omitempty"`
	OtherID        string          `json:"other_id"`
	OtherModel     string          `json:"other_model,omitempty"`
	Tolerance      WeightTolerance `json:"tolerance"`
}

// PairWeightTolerance computes the exact relative weight-perturbation radius
// x* = (P - N - eps) / (P + N) for candidate over other under preferences,
// where P = sum w_i max(d_i, 0), N = sum w_i max(-d_i, 0), d_i = A.Low_i - B.High_i,
// and weights w_i are normalized once without post-perturbation renormalization.
//
// The existing robustlyLeads comparator remains authoritative at the checked
// sensitivity (default 0.20), including within floating-point roundoff of the
// threshold.
func PairWeightTolerance(candidate, other PreferenceResult, preferences []Preference) WeightTolerance {
	sensitivity := checkedSensitivity(candidate)
	pos, neg, ok := accumulateToleranceTerms(candidate, other, preferences)
	if !ok {
		return WeightTolerance{
			State:              WeightToleranceInsufficient,
			CheckedSensitivity: sensitivity,
			Summary:            "insufficient evidence",
		}
	}
	survives := robustlyLeads(candidate, other, preferences)
	baselineMargin := pos - neg
	denom := pos + neg
	if baselineMargin <= weightToleranceEpsilon || denom <= 0 {
		return WeightTolerance{
			State:               WeightToleranceNoBaselineGuarantee,
			CheckedSensitivity:  sensitivity,
			SurvivesSensitivity: survives,
			Summary:             "not guaranteed even at current weights",
		}
	}
	threshold := math.Max(0, math.Min(1, (baselineMargin-weightToleranceEpsilon)/denom))
	rounded := roundTolerance(threshold)
	return WeightTolerance{
		State:               WeightToleranceGuaranteed,
		Threshold:           &rounded,
		CheckedSensitivity:  sensitivity,
		SurvivesSensitivity: survives,
		Summary:             formatWeightToleranceSummary(threshold, sensitivity, survives, ""),
	}
}

func accumulateToleranceTerms(candidate, other PreferenceResult, preferences []Preference) (pos, neg float64, ok bool) {
	if len(preferences) == 0 || len(candidate.Metrics) != len(preferences) || len(other.Metrics) != len(preferences) {
		return 0, 0, false
	}
	totalWeight := preferenceWeightTotal(preferences)
	if !finiteMetric(totalWeight) || totalWeight <= 0 {
		return 0, 0, false
	}
	for i, pref := range preferences {
		if !finiteMetric(pref.Weight) || pref.Weight < 0 {
			return 0, 0, false
		}
		cm, om := candidate.Metrics[i], other.Metrics[i]
		if cm.Requirement != pref.Requirement || om.Requirement != pref.Requirement ||
			!validMetricBounds(cm) || !validMetricBounds(om) {
			return 0, 0, false
		}
		w := pref.Weight / totalWeight
		if d := cm.Low - om.High; d >= 0 {
			pos += w * d
		} else {
			neg += w * (-d)
		}
	}
	return pos, neg, true
}

func validMetricBounds(m PreferenceMetric) bool {
	return finiteMetric(m.Low) && finiteMetric(m.High) && m.Low <= m.High
}

func checkedSensitivity(pref PreferenceResult) float64 {
	if finiteMetric(pref.Sensitivity) && pref.Sensitivity > 0 && pref.Sensitivity < 1 {
		return pref.Sensitivity
	}
	return defaultWeightSensitivity
}

func roundTolerance(v float64) float64 {
	scale := math.Pow(10, weightToleranceRoundDigits)
	return math.Round(v*scale) / scale
}

func formatWeightToleranceSummary(threshold, sensitivity float64, survives bool, limiting string) string {
	pctText := formatApproximatePercent(threshold)
	checkedPct := int(math.Round(sensitivity * 100))
	suffix := ""
	if limiting != "" {
		suffix = " (limiting candidate: " + limiting + ")"
	}
	if survives {
		return fmt.Sprintf("guaranteed across the measured bounds below about %s weight perturbation%s", pctText, suffix)
	}
	return fmt.Sprintf("lead no longer guaranteed at the %d%% check; the guarantee ends near %s%s", checkedPct, pctText, suffix)
}

func formatApproximatePercent(fraction float64) string {
	pct := fraction * 100
	switch {
	case pct < 0.1:
		return "<0.1%"
	case pct < 1.0:
		return fmt.Sprintf("%.1f%%", pct)
	default:
		return fmt.Sprintf("%.0f%%", math.Round(pct))
	}
}

// attachReviewWeightTolerance computes pairwise and overall preference-weight
// tolerances for eligible comparable candidates without altering report.State
// or report.Lead.
func attachReviewWeightTolerance(report *ReviewReport, spec Spec) {
	if report == nil || len(spec.Preferences) == 0 {
		return
	}
	eligible := eligibleReviewCandidates(report.Candidates)
	if len(eligible) < 2 {
		return
	}
	if !reviewToleranceInputsReady(report, eligible) {
		report.WeightTolerance = &WeightTolerance{
			State:              WeightToleranceInsufficient,
			CheckedSensitivity: defaultWeightSensitivity,
			Summary:            "insufficient evidence",
		}
		return
	}
	pairs, byCandidate := computePairwiseTolerances(eligible, spec.Preferences)
	report.PairwiseTolerances = pairs
	if report.State == "exploration-lead" && report.Lead != "" {
		tol := summarizeCandidateTolerance(byCandidate[report.Lead], true)
		report.WeightTolerance = &tol
		return
	}
	report.WeightTolerance = bestTradeoffBaselineTolerance(eligible, byCandidate)
}

func eligibleReviewCandidates(candidates []Candidate) []Candidate {
	var eligible []Candidate
	for _, c := range candidates {
		if c.State == "eligible" {
			eligible = append(eligible, c)
		}
	}
	return eligible
}

func reviewToleranceInputsReady(report *ReviewReport, eligible []Candidate) bool {
	if report.Comparison == nil || !report.Comparison.Ready {
		return false
	}
	for _, c := range eligible {
		if c.Preference == nil {
			return false
		}
	}
	return true
}

func computePairwiseTolerances(eligible []Candidate, preferences []Preference) ([]PairwiseWeightTolerance, map[string][]PairwiseWeightTolerance) {
	var pairs []PairwiseWeightTolerance
	byCandidate := make(map[string][]PairwiseWeightTolerance, len(eligible))
	for _, a := range eligible {
		for _, b := range eligible {
			if a.ID == b.ID {
				continue
			}
			pair := PairwiseWeightTolerance{
				CandidateID:    a.ID,
				CandidateModel: a.Model,
				OtherID:        b.ID,
				OtherModel:     b.Model,
				Tolerance:      PairWeightTolerance(*a.Preference, *b.Preference, preferences),
			}
			pairs = append(pairs, pair)
			byCandidate[a.ID] = append(byCandidate[a.ID], pair)
		}
	}
	return pairs, byCandidate
}

func bestTradeoffBaselineTolerance(eligible []Candidate, byCandidate map[string][]PairwiseWeightTolerance) *WeightTolerance {
	var best *WeightTolerance
	for _, c := range eligible {
		summary := summarizeCandidateTolerance(byCandidate[c.ID], false)
		if summary.State != WeightToleranceGuaranteed || summary.Threshold == nil {
			continue
		}
		if best == nil || *summary.Threshold > *best.Threshold {
			cp := summary
			best = &cp
		}
	}
	if best != nil {
		return best
	}
	return &WeightTolerance{
		State:              WeightToleranceNoBaselineGuarantee,
		CheckedSensitivity: defaultWeightSensitivity,
		Summary:            "not guaranteed even at current weights",
	}
}

func summarizeCandidateTolerance(pairs []PairwiseWeightTolerance, overallSurvives bool) WeightTolerance {
	if len(pairs) == 0 {
		return WeightTolerance{
			State:              WeightToleranceInsufficient,
			CheckedSensitivity: defaultWeightSensitivity,
			Summary:            "insufficient evidence",
		}
	}
	var weakest *PairwiseWeightTolerance
	for i := range pairs {
		p := &pairs[i]
		switch p.Tolerance.State {
		case WeightToleranceInsufficient:
			return WeightTolerance{
				State:                  WeightToleranceInsufficient,
				CheckedSensitivity:     p.Tolerance.CheckedSensitivity,
				SurvivesSensitivity:    overallSurvives,
				LimitingCandidateID:    p.OtherID,
				LimitingCandidateModel: p.OtherModel,
				Summary:                "insufficient evidence",
			}
		case WeightToleranceNoBaselineGuarantee:
			return WeightTolerance{
				State:                  WeightToleranceNoBaselineGuarantee,
				CheckedSensitivity:     p.Tolerance.CheckedSensitivity,
				SurvivesSensitivity:    overallSurvives,
				LimitingCandidateID:    p.OtherID,
				LimitingCandidateModel: p.OtherModel,
				Summary:                "not guaranteed even at current weights",
			}
		case WeightToleranceGuaranteed:
			if weakest == nil || *p.Tolerance.Threshold < *weakest.Tolerance.Threshold {
				weakest = p
			}
		}
	}
	if weakest == nil || weakest.Tolerance.Threshold == nil {
		return WeightTolerance{
			State:              WeightToleranceInsufficient,
			CheckedSensitivity: defaultWeightSensitivity,
			Summary:            "insufficient evidence",
		}
	}
	limiting := weakest.OtherModel
	if limiting == "" {
		limiting = weakest.OtherID
	}
	// Only append the limiting-candidate parenthetical when there are multiple
	// opponents (3+ eligible candidates), or always set the structured fields.
	limitingNote := ""
	if len(pairs) > 1 {
		limitingNote = limiting
	}
	threshold := *weakest.Tolerance.Threshold
	return WeightTolerance{
		State:                  WeightToleranceGuaranteed,
		Threshold:              &threshold,
		CheckedSensitivity:     weakest.Tolerance.CheckedSensitivity,
		SurvivesSensitivity:    overallSurvives,
		LimitingCandidateID:    weakest.OtherID,
		LimitingCandidateModel: weakest.OtherModel,
		Summary:                formatWeightToleranceSummary(threshold, weakest.Tolerance.CheckedSensitivity, overallSurvives, limitingNote),
	}
}
