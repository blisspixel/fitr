package experiment

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const ABAcceptedWorkReportSchema = "fitr.experiment.ab.accepted-work.v1"

// ABAcceptedWorkArm holds one endpoint's observations for one round of a
// paired throughput + correctness/timeout pack (#149). CompletedTokensPerSec
// is a pointer so unobserved timing stays nil rather than an imputed zero.
type ABAcceptedWorkArm struct {
	CompletedTokensPerSec    *float64 `json:"completed_tokens_per_sec,omitempty"`
	TotalWallSeconds         float64  `json:"total_wall_seconds"`
	PlannedTasks             int      `json:"planned_tasks"`
	CompletedTasks           int      `json:"completed_tasks"`
	AcceptedTasks            int      `json:"accepted_tasks"`
	IncompleteOrTimeoutTasks int      `json:"incomplete_or_timeout_tasks,omitempty"`
	RetryCount               int      `json:"retry_count,omitempty"`
	CacheState               string   `json:"cache_state"` // "cold" | "hot" | "unobserved"
}

// ABAcceptedWorkRound pairs EndpointA and EndpointB at one prompt depth under
// a sealed counterbalanced order with cross-endpoint idle verification.
type ABAcceptedWorkRound struct {
	Round             int               `json:"round"`
	Depth             int               `json:"depth"`
	Order             string            `json:"order"` // "AB" | "BA"
	ArmA              ABAcceptedWorkArm `json:"arm_a"`
	ArmB              ABAcceptedWorkArm `json:"arm_b"`
	OtherEndpointIdle bool              `json:"other_endpoint_idle"`
}

// ABAcceptedWorkDepthSummary separates completed-only token throughput from
// independently accepted work, incomplete/retry overhead, total wall time,
// and run-level independent units (#149).
type ABAcceptedWorkDepthSummary struct {
	Depth                   int      `json:"depth"`
	RunLevelUnits           int      `json:"run_level_units"`
	FrozenPlannedTasks      int      `json:"frozen_planned_tasks_per_arm"`
	RawThroughputVerdict    string   `json:"raw_throughput_verdict"`
	RawThroughputMeanDiff   float64  `json:"raw_throughput_mean_diff"`
	RawThroughputCILow      float64  `json:"raw_throughput_ci_low"`
	RawThroughputCIHigh     float64  `json:"raw_throughput_ci_high"`
	CompletedOnlyTimingNote string   `json:"completed_only_timing_note,omitempty"`
	ArmAAccepted            int      `json:"arm_a_accepted"`
	ArmAPlanned             int      `json:"arm_a_planned"`
	ArmAIncomplete          int      `json:"arm_a_incomplete,omitempty"`
	ArmARetries             int      `json:"arm_a_retries,omitempty"`
	ArmATotalWallSeconds    float64  `json:"arm_a_total_wall_seconds"`
	ArmAUnobservedTimings   int      `json:"arm_a_unobserved_timings,omitempty"`
	ArmBAccepted            int      `json:"arm_b_accepted"`
	ArmBPlanned             int      `json:"arm_b_planned"`
	ArmBIncomplete          int      `json:"arm_b_incomplete,omitempty"`
	ArmBRetries             int      `json:"arm_b_retries,omitempty"`
	ArmBTotalWallSeconds    float64  `json:"arm_b_total_wall_seconds"`
	ArmBUnobservedTimings   int      `json:"arm_b_unobserved_timings,omitempty"`
	AcceptedPerMinuteA      *float64 `json:"accepted_per_minute_a,omitempty"`
	AcceptedPerMinuteB      *float64 `json:"accepted_per_minute_b,omitempty"`
	OrderSignFlipped        bool     `json:"order_sign_flipped,omitempty"`
	ContaminatedRounds      int      `json:"contaminated_rounds,omitempty"`
	QualificationVerdict    string   `json:"qualification_verdict"`
	Reason                  string   `json:"reason"`
	RouteRecommendation     bool     `json:"route_recommendation"`
}

// ABAcceptedWorkReport pairs raw A/B speed with same-pack accepted-work
// qualification so a challenger faster only on surviving generations is never
// declared a clean win (#149).
type ABAcceptedWorkReport struct {
	Schema            string                       `json:"schema"`
	Plan              ABPlan                       `json:"plan"`
	RequestPackDigest string                       `json:"request_pack_digest"`
	FrozenEligibility string                       `json:"frozen_eligibility"`
	Comparisons       []ABAcceptedWorkDepthSummary `json:"comparisons"`
	Narrative         string                       `json:"narrative"`
}

// AnalyzeABAcceptedWork evaluates paired counterbalanced rounds holding
// artifact digest, request pack, and prompt depth constant while preserving
// scored correctness, accepted-work denominators, unobserved timings, and
// total wall time.
func AnalyzeABAcceptedWork(plan ABPlan, requestPackDigest string, rounds []ABAcceptedWorkRound) (ABAcceptedWorkReport, error) {
	packDigest := strings.TrimSpace(requestPackDigest)
	if packDigest == "" {
		return ABAcceptedWorkReport{}, errors.New("request pack digest is required to bind paired accepted-work comparison")
	}
	byDepth := map[int][]ABAcceptedWorkRound{}
	for _, r := range rounds {
		if err := validateABAcceptedWorkRound(r); err != nil {
			return ABAcceptedWorkReport{}, err
		}
		byDepth[r.Depth] = append(byDepth[r.Depth], r)
	}
	rep := ABAcceptedWorkReport{
		Schema:            ABAcceptedWorkReportSchema,
		Plan:              plan,
		RequestPackDigest: packDigest,
		FrozenEligibility: "sealed_before_run",
	}
	var narrativeParts []string
	for _, depth := range plan.Depths {
		summary := summarizeABAcceptedWorkDepth(depth, byDepth[depth])
		rep.Comparisons = append(rep.Comparisons, summary)
		narrativeParts = append(narrativeParts, formatABAcceptedWorkNarrative(summary))
	}
	rep.Narrative = strings.Join(narrativeParts, "\n")
	return rep, nil
}

func validateABAcceptedWorkRound(r ABAcceptedWorkRound) error {
	if r.Order != "AB" && r.Order != "BA" {
		return fmt.Errorf("round %d order %q must be AB or BA", r.Round, r.Order)
	}
	if err := validateABAcceptedWorkArm("arm_a", r.ArmA); err != nil {
		return fmt.Errorf("round %d: %w", r.Round, err)
	}
	if err := validateABAcceptedWorkArm("arm_b", r.ArmB); err != nil {
		return fmt.Errorf("round %d: %w", r.Round, err)
	}
	if r.ArmA.PlannedTasks != r.ArmB.PlannedTasks {
		return fmt.Errorf("round %d planned tasks mismatch (%d vs %d); sample eligibility must be frozen before run",
			r.Round, r.ArmA.PlannedTasks, r.ArmB.PlannedTasks)
	}
	return nil
}

func validateABAcceptedWorkArm(label string, arm ABAcceptedWorkArm) error {
	if arm.PlannedTasks <= 0 || arm.CompletedTasks < 0 || arm.AcceptedTasks < 0 ||
		arm.IncompleteOrTimeoutTasks < 0 || arm.RetryCount < 0 {
		return fmt.Errorf("%s has invalid task or retry counts", label)
	}
	if arm.CompletedTasks > arm.PlannedTasks || arm.AcceptedTasks > arm.CompletedTasks {
		return fmt.Errorf("%s accepted/completed counts exceed frozen planned denominator", label)
	}
	if math.IsNaN(arm.TotalWallSeconds) || math.IsInf(arm.TotalWallSeconds, 0) || arm.TotalWallSeconds < 0 {
		return fmt.Errorf("%s total_wall_seconds must be finite and non-negative", label)
	}
	if arm.CompletedTokensPerSec != nil {
		v := *arm.CompletedTokensPerSec
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("%s completed_tokens_per_sec must be finite and positive when observed", label)
		}
	}
	switch arm.CacheState {
	case "cold", "hot", "unobserved":
		return nil
	default:
		return fmt.Errorf("%s unsupported cache_state %q", label, arm.CacheState)
	}
}

func summarizeABAcceptedWorkDepth(depth int, rounds []ABAcceptedWorkRound) ABAcceptedWorkDepthSummary {
	s := ABAcceptedWorkDepthSummary{Depth: depth, RouteRecommendation: false}
	var diffs, abDiffs, baDiffs []float64
	for _, r := range rounds {
		if !r.OtherEndpointIdle {
			s.ContaminatedRounds++
			continue
		}
		s.RunLevelUnits++
		accumulateArmStats(&s, r.ArmA, r.ArmB)
		if r.ArmA.CompletedTokensPerSec != nil && r.ArmB.CompletedTokensPerSec != nil {
			d := *r.ArmB.CompletedTokensPerSec - *r.ArmA.CompletedTokensPerSec
			diffs = append(diffs, d)
			if r.Order == "AB" {
				abDiffs = append(abDiffs, d)
			} else {
				baDiffs = append(baDiffs, d)
			}
		}
	}
	s.FrozenPlannedTasks = s.ArmAPlanned
	if s.ArmAIncomplete > 0 || s.ArmBIncomplete > 0 {
		s.CompletedOnlyTimingNote = "completed-only tok/s excludes incomplete or timed-out generations; survivorship average cannot substitute for accepted work per total wall time"
	}
	s.AcceptedPerMinuteA = acceptedPerMinute(s.ArmAAccepted, s.ArmATotalWallSeconds)
	s.AcceptedPerMinuteB = acceptedPerMinute(s.ArmBAccepted, s.ArmBTotalWallSeconds)
	assignABAcceptedWorkVerdict(&s, diffs, abDiffs, baDiffs)
	return s
}

func accumulateArmStats(s *ABAcceptedWorkDepthSummary, a, b ABAcceptedWorkArm) {
	s.ArmAAccepted += a.AcceptedTasks
	s.ArmAPlanned += a.PlannedTasks
	s.ArmAIncomplete += a.IncompleteOrTimeoutTasks
	s.ArmARetries += a.RetryCount
	s.ArmATotalWallSeconds += a.TotalWallSeconds
	if a.CompletedTokensPerSec == nil {
		s.ArmAUnobservedTimings++
	}
	s.ArmBAccepted += b.AcceptedTasks
	s.ArmBPlanned += b.PlannedTasks
	s.ArmBIncomplete += b.IncompleteOrTimeoutTasks
	s.ArmBRetries += b.RetryCount
	s.ArmBTotalWallSeconds += b.TotalWallSeconds
	if b.CompletedTokensPerSec == nil {
		s.ArmBUnobservedTimings++
	}
}

func acceptedPerMinute(accepted int, wallSeconds float64) *float64 {
	if wallSeconds <= 0 {
		return nil
	}
	v := math.Round((float64(accepted)/(wallSeconds/60.0))*1e4) / 1e4
	return &v
}

func assignABAcceptedWorkVerdict(s *ABAcceptedWorkDepthSummary, diffs, abDiffs, baDiffs []float64) {
	if s.ContaminatedRounds > 0 {
		s.RawThroughputVerdict = "contaminated"
		s.QualificationVerdict = "contaminated"
		s.Reason = fmt.Sprintf("%d round(s) had cross-endpoint interference (peer not idle)", s.ContaminatedRounds)
		return
	}
	if s.ArmAUnobservedTimings > 0 || s.ArmBUnobservedTimings > 0 {
		s.RawThroughputVerdict = "unobserved"
		s.QualificationVerdict = "inconclusive"
		s.Reason = fmt.Sprintf("unobserved timings retained without zero imputation (arm_a=%d arm_b=%d)",
			s.ArmAUnobservedTimings, s.ArmBUnobservedTimings)
		return
	}
	if len(diffs) < minABRounds || len(abDiffs) == 0 || len(baDiffs) == 0 {
		s.RawThroughputVerdict = "no_resolved_difference"
		s.QualificationVerdict = "inconclusive"
		s.Reason = "insufficient counterbalanced run-level rounds"
		return
	}
	s.RawThroughputMeanDiff, s.RawThroughputCILow, s.RawThroughputCIHigh = pairedDiffT95(diffs)
	abMean, baMean := meanSlice(abDiffs), meanSlice(baDiffs)
	if (abMean > 0 && baMean < 0) || (abMean < 0 && baMean > 0) {
		s.OrderSignFlipped = true
		s.RawThroughputVerdict = "no_resolved_difference"
		s.QualificationVerdict = "inconclusive"
		s.Reason = "completed-only throughput flipped sign between AB and BA orders"
		return
	}
	if s.RawThroughputCILow <= 0 && s.RawThroughputCIHigh >= 0 {
		s.RawThroughputVerdict = "no_resolved_difference"
		s.QualificationVerdict = "inconclusive"
		s.Reason = "95% paired throughput interval covers zero"
		return
	}
	if s.RawThroughputMeanDiff > 0 {
		s.RawThroughputVerdict = "b_higher"
		evaluateWinningArmQualification(s, true)
		return
	}
	s.RawThroughputVerdict = "a_higher"
	evaluateWinningArmQualification(s, false)
}

func evaluateWinningArmQualification(s *ABAcceptedWorkDepthSummary, bFaster bool) {
	if bFaster {
		bRateBetterOrEqual := s.AcceptedPerMinuteA != nil && s.AcceptedPerMinuteB != nil && *s.AcceptedPerMinuteB >= *s.AcceptedPerMinuteA
		if s.ArmBAccepted < s.ArmAAccepted || s.ArmBIncomplete > s.ArmAIncomplete || s.ArmBRetries > s.ArmARetries || !bRateBetterOrEqual {
			s.QualificationVerdict = "throughput_win_rejected_by_accepted_work"
			s.Reason = fmt.Sprintf(
				"B was faster on completed-only tok/s (+%.2f) but degraded accepted work or retry/wall efficiency (B %d/%d, incomplete=%d, retries=%d, wall=%.1fs vs A %d/%d, incomplete=%d, retries=%d, wall=%.1fs); never a clean win",
				s.RawThroughputMeanDiff,
				s.ArmBAccepted, s.ArmBPlanned, s.ArmBIncomplete, s.ArmBRetries, s.ArmBTotalWallSeconds,
				s.ArmAAccepted, s.ArmAPlanned, s.ArmAIncomplete, s.ArmARetries, s.ArmATotalWallSeconds)
			return
		}
		s.QualificationVerdict = "clean_win_b"
		s.Reason = fmt.Sprintf(
			"B improved completed throughput (+%.2f tok/s) with no accepted-work loss (%d/%d vs %d/%d) and lower/equal wall overhead (%.1fs vs %.1fs); runtime effect only, not a route recommendation",
			s.RawThroughputMeanDiff, s.ArmBAccepted, s.ArmBPlanned, s.ArmAAccepted, s.ArmAPlanned,
			s.ArmBTotalWallSeconds, s.ArmATotalWallSeconds)
		return
	}
	aRateBetterOrEqual := s.AcceptedPerMinuteA != nil && s.AcceptedPerMinuteB != nil && *s.AcceptedPerMinuteA >= *s.AcceptedPerMinuteB
	if s.ArmAAccepted < s.ArmBAccepted || s.ArmAIncomplete > s.ArmBIncomplete || s.ArmARetries > s.ArmBRetries || !aRateBetterOrEqual {
		s.QualificationVerdict = "throughput_win_rejected_by_accepted_work"
		s.Reason = fmt.Sprintf(
			"A was faster on completed-only tok/s (%.2f) but degraded accepted work or retry/wall efficiency (A %d/%d vs B %d/%d); never a clean win",
			s.RawThroughputMeanDiff, s.ArmAAccepted, s.ArmAPlanned, s.ArmBAccepted, s.ArmBPlanned)
		return
	}
	s.QualificationVerdict = "clean_win_a"
	s.Reason = fmt.Sprintf(
		"A improved completed throughput (%.2f tok/s) with no accepted-work loss (%d/%d vs %d/%d); runtime effect only, not a route recommendation",
		s.RawThroughputMeanDiff, s.ArmAAccepted, s.ArmAPlanned, s.ArmBAccepted, s.ArmBPlanned)
}

func formatABAcceptedWorkNarrative(s ABAcceptedWorkDepthSummary) string {
	return fmt.Sprintf(
		"depth=%d run_units=%d verdict=%s raw_tps=%s arm_a=%d/%d(wall=%.1fs,unobs=%d) arm_b=%d/%d(wall=%.1fs,unobs=%d): %s",
		s.Depth, s.RunLevelUnits, s.QualificationVerdict, s.RawThroughputVerdict,
		s.ArmAAccepted, s.ArmAPlanned, s.ArmATotalWallSeconds, s.ArmAUnobservedTimings,
		s.ArmBAccepted, s.ArmBPlanned, s.ArmBTotalWallSeconds, s.ArmBUnobservedTimings,
		s.Reason,
	)
}
