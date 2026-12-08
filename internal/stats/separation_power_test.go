package stats

import (
	"math"
	"testing"
)

func TestPredictMeanSeparationPowerRejectsCoinFlipBudgets(t *testing.T) {
	// From issue #193: expected-interval non-overlap approves budgets whose true
	// separation probability at the declared gap is only ~53-70%.
	cases := []struct {
		name     string
		cv       float64
		gap      float64
		oldK     int
		wantMinK int
	}{
		{name: "5pct cv 15pct gap", cv: 0.05, gap: 0.15, oldK: 5, wantMinK: 6},
		{name: "8pct cv 20pct gap", cv: 0.08, gap: 0.20, oldK: 6, wantMinK: 8},
		{name: "5pct cv 8pct gap", cv: 0.05, gap: 0.08, oldK: 9, wantMinK: 14},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sep, err := PredictMeanSeparation(tc.cv, 1+tc.gap, tc.oldK)
			if err != nil {
				t.Fatal(err)
			}
			if sep.Separable {
				t.Errorf("PredictMeanSeparation(cv=%.3f, gap=%.3f, k=%d) approved coin-flip budget (P=%.4f)",
					tc.cv, tc.gap, tc.oldK, sep.Probability)
			}
			if sep.RequiredRepeats != tc.wantMinK {
				t.Errorf("RequiredRepeats = %d, want %d for 0.80 separation power", sep.RequiredRepeats, tc.wantMinK)
			}
			if sep.TargetPower != DefaultSeparationPowerTarget {
				t.Errorf("TargetPower = %v, want %v", sep.TargetPower, DefaultSeparationPowerTarget)
			}
		})
	}
}

func TestSeparationProbabilityMatchesMillionTrialGoldenVectors(t *testing.T) {
	// Independent 1,000,000-trial normal Monte Carlo golden vectors (PCG seed 7/193)
	// using fitr's exact TCrit975 non-overlapping 95% Student-t interval rule.
	// Deterministic 2D chi-quadrature must stay well within +/-0.01 (in practice <0.002).
	cases := []struct {
		name           string
		cvLow, cvHigh  float64
		gap            float64
		k              int
		mc1e6          float64
		wantSeparable  bool
		wantRequiredK  int
		equalCVAssumed bool
	}{
		{name: "1.6pct/8pct k=4", cvLow: 0.016, cvHigh: 0.016, gap: 0.08, k: 4, mc1e6: 0.947868, wantSeparable: true, wantRequiredK: 4, equalCVAssumed: true},
		{name: "3pct/10pct k=5", cvLow: 0.03, cvHigh: 0.03, gap: 0.10, k: 5, mc1e6: 0.832886, wantSeparable: true, wantRequiredK: 5, equalCVAssumed: true},
		{name: "5pct/15pct k=5", cvLow: 0.05, cvHigh: 0.05, gap: 0.15, k: 5, mc1e6: 0.703828, wantSeparable: false, wantRequiredK: 6, equalCVAssumed: true},
		{name: "5pct/15pct k=6", cvLow: 0.05, cvHigh: 0.05, gap: 0.15, k: 6, mc1e6: 0.858735, wantSeparable: true, wantRequiredK: 6, equalCVAssumed: true},
		{name: "8pct/20pct k=6", cvLow: 0.08, cvHigh: 0.08, gap: 0.20, k: 6, mc1e6: 0.648550, wantSeparable: false, wantRequiredK: 8, equalCVAssumed: true},
		{name: "8pct/20pct k=8", cvLow: 0.08, cvHigh: 0.08, gap: 0.20, k: 8, mc1e6: 0.867704, wantSeparable: true, wantRequiredK: 8, equalCVAssumed: true},
		{name: "5pct/8pct k=9", cvLow: 0.05, cvHigh: 0.05, gap: 0.08, k: 9, mc1e6: 0.536039, wantSeparable: false, wantRequiredK: 14, equalCVAssumed: true},
		{name: "5pct/8pct k=14", cvLow: 0.05, cvHigh: 0.05, gap: 0.08, k: 14, mc1e6: 0.838846, wantSeparable: true, wantRequiredK: 14, equalCVAssumed: true},
		{name: "5pct/8pct k=20", cvLow: 0.05, cvHigh: 0.05, gap: 0.08, k: 20, mc1e6: 0.966926, wantSeparable: true, wantRequiredK: 14, equalCVAssumed: true},
		{name: "unequal 5pct/8pct gap=8pct k=9", cvLow: 0.05, cvHigh: 0.08, gap: 0.08, k: 9, mc1e6: 0.286749, wantSeparable: false, wantRequiredK: 0},
		{name: "unequal 5pct/8pct gap=8pct k=14", cvLow: 0.05, cvHigh: 0.08, gap: 0.08, k: 14, mc1e6: 0.538372, wantSeparable: false, wantRequiredK: 0},
		{name: "unequal 5pct/8pct gap=8pct k=20", cvLow: 0.05, cvHigh: 0.08, gap: 0.08, k: 20, mc1e6: 0.764811, wantSeparable: false, wantRequiredK: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prob, err := SeparationProbability(tc.cvLow, tc.cvHigh, 1+tc.gap, tc.k)
			if err != nil {
				t.Fatal(err)
			}
			if diff := math.Abs(prob - tc.mc1e6); diff > 0.005 {
				t.Errorf("SeparationProbability = %.6f, mc1e6 = %.6f (diff %.6f > 0.005)", prob, tc.mc1e6, diff)
			}
			opts := MeanSeparationOptions{
				Ratio:       1 + tc.gap,
				Repeats:     tc.k,
				TargetPower: DefaultSeparationPowerTarget,
			}
			if tc.equalCVAssumed {
				opts.CV = tc.cvLow
			} else {
				opts.CVLow = tc.cvLow
				opts.CVHigh = tc.cvHigh
			}
			sep, err := PredictMeanSeparationWithOptions(opts)
			if err != nil {
				t.Fatal(err)
			}
			if sep.Separable != tc.wantSeparable {
				t.Errorf("Separable = %v, want %v (P=%.4f)", sep.Separable, tc.wantSeparable, sep.Probability)
			}
			if sep.RequiredRepeats != tc.wantRequiredK {
				t.Errorf("RequiredRepeats = %d, want %d", sep.RequiredRepeats, tc.wantRequiredK)
			}
			if sep.EqualCVAssumed != tc.equalCVAssumed {
				t.Errorf("EqualCVAssumed = %v, want %v", sep.EqualCVAssumed, tc.equalCVAssumed)
			}
		})
	}
}

func TestCVUpperBoundAndSensitivity(t *testing.T) {
	// df = 2 (n = 3): chi2_{0.05, 2} = -2*ln(0.95) = 0.1025865888 -> sqrt(2/chi2) = 4.41539...
	upper, ok := CVUpperBound(0.016, 3)
	if !ok {
		t.Fatal("CVUpperBound(0.016, 3) returned false")
	}
	wantFactor := math.Sqrt(2.0 / (-2.0 * math.Log(0.95)))
	want := 0.016 * wantFactor
	if math.Abs(upper-want) > 1e-6 {
		t.Fatalf("CVUpperBound(0.016, 3) = %.8f, want %.8f", upper, want)
	}
	// Larger df must tighten the upper bound monotonically.
	upper10, ok := CVUpperBound(0.016, 10)
	if !ok || upper10 >= upper || upper10 <= 0.016 {
		t.Fatalf("CVUpperBound(0.016, 10) = %.6f, want in (0.016, %.6f)", upper10, upper)
	}
	// Invalid inputs fail closed.
	if _, ok := CVUpperBound(0, 3); ok {
		t.Fatal("zero CV accepted")
	}
	if _, ok := CVUpperBound(0.05, 1); ok {
		t.Fatal("sample count 1 accepted")
	}

	// Sensitivity on single-CV plan populates both adverse unequal-CV and upper-SD cases.
	sep, err := PredictMeanSeparationWithOptions(MeanSeparationOptions{
		CV:               0.05,
		Ratio:            1.08,
		Repeats:          14,
		PriorSampleCount: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sep.Separable || !sep.EqualCVAssumed {
		t.Fatalf("sep = %+v, want separable with equal CV assumed", sep)
	}
	if sep.AdverseOtherCV <= 0.05 || sep.AdverseProbability >= sep.Probability {
		t.Fatalf("adverse sensitivity did not drop power: %+v", sep)
	}
	if sep.UpperCV <= 0.05 || sep.UpperProbability >= sep.Probability {
		t.Fatalf("upper-SD sensitivity did not drop power: %+v", sep)
	}
}

func TestPredictMeanSeparationWithOptionsValidation(t *testing.T) {
	invalid := []MeanSeparationOptions{
		{CVLow: 0.05, CVHigh: 0, Ratio: 1.08, Repeats: 5},
		{CVLow: -0.05, CVHigh: 0.05, Ratio: 1.08, Repeats: 5},
		{CV: 0.05, Ratio: 1.08, Repeats: 5, TargetPower: 1.0},
		{CV: 0.05, Ratio: 1.08, Repeats: 5, TargetPower: -0.1},
		{CV: 0.05, Ratio: 1.08, Repeats: 5, TargetPower: math.NaN()},
	}
	for _, opts := range invalid {
		if _, err := PredictMeanSeparationWithOptions(opts); err == nil {
			t.Errorf("PredictMeanSeparationWithOptions(%+v) unexpectedly succeeded", opts)
		}
	}
}
