package role

import (
	"math"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/experiment"
)

func comparisonReadyStub() *experiment.Comparison {
	return &experiment.Comparison{Ready: true}
}

func directWorstCornerMargin(candidate, other PreferenceResult, preferences []Preference, x float64) float64 {
	total := preferenceWeightTotal(preferences)
	var margin float64
	for i, pref := range preferences {
		w := pref.Weight / total
		d := candidate.Metrics[i].Low - other.Metrics[i].High
		mult := 1 - x
		if d < 0 {
			mult = 1 + x
		}
		margin += w * mult * d
	}
	return margin
}

func TestPairWeightToleranceWorkedExampleOne(t *testing.T) {
	prefs := []Preference{
		{Requirement: "speed", Weight: 0.6},
		{Requirement: "memory", Weight: 0.4},
	}
	candA := PreferenceResult{
		Sensitivity: 0.2,
		Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.85, Low: 0.80, High: 0.90},
			{Requirement: "memory", Estimate: 0.55, Low: 0.50, High: 0.60},
		},
	}
	candB := PreferenceResult{
		Sensitivity: 0.2,
		Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.45, Low: 0.40, High: 0.50},
			{Requirement: "memory", Estimate: 0.55, Low: 0.50, High: 0.60},
		},
	}
	tol := PairWeightTolerance(candA, candB, prefs)
	if tol.State != WeightToleranceGuaranteed || tol.Threshold == nil || !tol.SurvivesSensitivity || !robustlyLeads(candA, candB, prefs) {
		t.Fatalf("unexpected example 1 tolerance: %+v", tol)
	}
	wantX := (0.18 - 0.04 - weightToleranceEpsilon) / (0.18 + 0.04)
	if math.Abs(*tol.Threshold-wantX) > 1e-6 || math.Abs(directWorstCornerMargin(candA, candB, prefs, 0.20)-0.096) > 1e-12 {
		t.Fatalf("threshold = %.8f, want %.8f", *tol.Threshold, wantX)
	}
	if directWorstCornerMargin(candA, candB, prefs, wantX-1e-4) <= weightToleranceEpsilon ||
		directWorstCornerMargin(candA, candB, prefs, wantX+1e-4) > weightToleranceEpsilon {
		t.Fatal("direct worst-corner check disagreed with threshold")
	}
	if !strings.Contains(tol.Summary, "guaranteed across the measured bounds below about 64% weight perturbation") {
		t.Fatalf("summary = %q", tol.Summary)
	}
	if strings.Contains(strings.ToLower(tol.Summary), "wins") || strings.Contains(strings.ToLower(tol.Summary), "revers") {
		t.Fatalf("summary must not claim B wins or order reverses: %q", tol.Summary)
	}
}

func TestPairWeightToleranceWorkedExampleTwoAndControl(t *testing.T) {
	prefs := []Preference{
		{Requirement: "speed", Weight: 0.5},
		{Requirement: "memory", Weight: 0.5},
	}
	candA := PreferenceResult{
		Sensitivity: 0.2,
		Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.75, Low: 0.70, High: 0.80},
			{Requirement: "memory", Estimate: 0.65, Low: 0.60, High: 0.70},
		},
	}
	candB := PreferenceResult{
		Sensitivity: 0.2,
		Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.55, Low: 0.50, High: 0.60},
			{Requirement: "memory", Estimate: 0.60, Low: 0.52, High: 0.68},
		},
	}
	tol := PairWeightTolerance(candA, candB, prefs)
	if tol.State != WeightToleranceGuaranteed || tol.Threshold == nil || tol.SurvivesSensitivity || robustlyLeads(candA, candB, prefs) {
		t.Fatalf("unexpected example 2 tolerance: %+v", tol)
	}
	wantX := (0.010 - weightToleranceEpsilon) / 0.09
	if math.Abs(*tol.Threshold-wantX) > 1e-6 || math.Abs(directWorstCornerMargin(candA, candB, prefs, 0.20)-(-0.008)) > 1e-12 {
		t.Fatalf("threshold = %.8f, want %.8f", *tol.Threshold, wantX)
	}
	if !strings.Contains(tol.Summary, "lead no longer guaranteed at the 20% check; the guarantee ends near 11%") {
		t.Fatalf("summary = %q", tol.Summary)
	}
	if strings.Contains(strings.ToLower(tol.Summary), "revers") || strings.Contains(strings.ToLower(tol.Summary), "wins") {
		t.Fatalf("summary must never claim point-estimate order reverses: %q", tol.Summary)
	}
	// Failing A's guarantee must not infer B leads.
	if tolB := PairWeightTolerance(candB, candA, prefs); tolB.State != WeightToleranceNoBaselineGuarantee || tolB.SurvivesSensitivity {
		t.Fatalf("B over A = %+v, want no_baseline_guarantee", tolB)
	}
	// Control where B truly leads uses B's own bounds.
	one := []Preference{{Requirement: "speed", Weight: 1}}
	lowA := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{{Requirement: "speed", Estimate: 0.2, Low: 0.1, High: 0.3}}}
	highB := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{{Requirement: "speed", Estimate: 0.8, Low: 0.7, High: 0.9}}}
	if got := PairWeightTolerance(highB, lowA, one); got.State != WeightToleranceGuaranteed || !got.SurvivesSensitivity {
		t.Fatalf("control B over A = %+v, want guaranteed", got)
	}
}

func TestPairWeightToleranceExactlyAt20Percent(t *testing.T) {
	prefs := []Preference{
		{Requirement: "speed", Weight: 0.5},
		{Requirement: "memory", Weight: 0.5},
	}
	candA := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: 0.80, High: 0.90},
		{Requirement: "memory", Low: 0.40, High: 0.50},
	}}
	candB := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: 0.40, High: 0.50},
		{Requirement: "memory", Low: 0.50, High: 0.60},
	}}
	tol := PairWeightTolerance(candA, candB, prefs)
	if tol.SurvivesSensitivity || robustlyLeads(candA, candB, prefs) {
		t.Fatal("exact zero margin at 20% must not pass strict > 1e-12 comparator")
	}
	if tol.State != WeightToleranceGuaranteed || tol.Threshold == nil || math.Abs(*tol.Threshold-0.2) > 1e-6 {
		t.Fatalf("got %+v, want guaranteed_below_threshold near 0.2", tol)
	}
}

func TestPairWeightToleranceBoundaryStates(t *testing.T) {
	prefs := []Preference{
		{Requirement: "speed", Weight: 0.5},
		{Requirement: "memory", Weight: 0.5},
	}
	lo := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: 0.40, High: 0.50},
		{Requirement: "memory", Low: 0.40, High: 0.50},
	}}
	hi := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: 0.70, High: 0.80},
		{Requirement: "memory", Low: 0.60, High: 0.70},
	}}
	if got := PairWeightTolerance(lo, hi, prefs); got.State != WeightToleranceNoBaselineGuarantee || got.Threshold != nil {
		t.Fatalf("no baseline lead = %+v", got)
	}
	if got := PairWeightTolerance(hi, lo, prefs); got.State != WeightToleranceGuaranteed || !got.SurvivesSensitivity || got.Threshold == nil || *got.Threshold < 0.999 {
		t.Fatalf("all nonnegative = %+v", got)
	}
	equal := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: 0.50, High: 0.50},
		{Requirement: "memory", Low: 0.50, High: 0.50},
	}}
	if got := PairWeightTolerance(equal, equal, prefs); got.State != WeightToleranceNoBaselineGuarantee || got.Threshold != nil {
		t.Fatalf("zero differences = %+v", got)
	}
	if got := PairWeightTolerance(PreferenceResult{}, PreferenceResult{}, prefs); got.State != WeightToleranceInsufficient || got.Summary != "insufficient evidence" {
		t.Fatalf("unavailable = %+v", got)
	}
	nanCand := PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
		{Requirement: "speed", Low: math.NaN(), High: 0.5},
		{Requirement: "memory", Low: 0.5, High: 0.6},
	}}
	if got := PairWeightTolerance(nanCand, nanCand, prefs); got.State != WeightToleranceInsufficient {
		t.Fatalf("NaN bounds = %+v, want insufficient_evidence", got)
	}
}

func TestAttachReviewWeightToleranceNamesLimitingCandidate(t *testing.T) {
	spec := Spec{
		Preferences: []Preference{
			{Requirement: "speed", Weight: 0.6},
			{Requirement: "memory", Weight: 0.4},
		},
	}
	lead := Candidate{
		ID: "cand-lead", Model: "qwen3:14b", State: "eligible",
		Preference: &PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.85, Low: 0.80, High: 0.90},
			{Requirement: "memory", Estimate: 0.55, Low: 0.50, High: 0.60},
		}},
	}
	closeRival := Candidate{
		ID: "cand-close", Model: "gemma3:12b", State: "eligible",
		Preference: &PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.45, Low: 0.40, High: 0.50},
			{Requirement: "memory", Estimate: 0.55, Low: 0.50, High: 0.60},
		}},
	}
	farRival := Candidate{
		ID: "cand-far", Model: "llama3:8b", State: "eligible",
		Preference: &PreferenceResult{Sensitivity: 0.2, Metrics: []PreferenceMetric{
			{Requirement: "speed", Estimate: 0.25, Low: 0.20, High: 0.30},
			{Requirement: "memory", Estimate: 0.35, Low: 0.30, High: 0.40},
		}},
	}
	report := ReviewReport{
		Role:       "coding",
		State:      "exploration-lead",
		Lead:       lead.ID,
		Candidates: []Candidate{lead, closeRival, farRival},
	}
	attachReviewWeightTolerance(&report, spec)
	if report.WeightTolerance == nil || report.WeightTolerance.State != WeightToleranceInsufficient {
		t.Fatalf("unready comparison tolerance = %+v, want insufficient_evidence", report.WeightTolerance)
	}
	report.Comparison = comparisonReadyStub()
	attachReviewWeightTolerance(&report, spec)
	if report.WeightTolerance == nil || report.WeightTolerance.State != WeightToleranceGuaranteed {
		t.Fatalf("overall tolerance = %+v, want guaranteed_below_threshold", report.WeightTolerance)
	}
	if report.WeightTolerance.LimitingCandidateID != closeRival.ID || report.WeightTolerance.LimitingCandidateModel != closeRival.Model {
		t.Fatalf("limiting = %q (%q), want %q (%q)",
			report.WeightTolerance.LimitingCandidateID, report.WeightTolerance.LimitingCandidateModel,
			closeRival.ID, closeRival.Model)
	}
	if !strings.Contains(report.WeightTolerance.Summary, closeRival.Model) || len(report.PairwiseTolerances) != 6 {
		t.Fatalf("summary=%q pairs=%d", report.WeightTolerance.Summary, len(report.PairwiseTolerances))
	}
}
