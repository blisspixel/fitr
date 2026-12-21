package stats

import (
	"math"
	"testing"
)

func TestCrossoverAnalysisSeparatesTreatmentFromPeriodDrift(t *testing.T) {
	// True treatment B - A = +10, period drift = +12 across rounds.
	// AB sees ~ +22, BA sees ~ -2: naive pooled t-CI covers zero [-9, +29],
	// whereas Hills-Armitage recovers treatment +10 and period +12 cleanly.
	ab := []float64{21.9, 22.1, 22.0}
	ba := []float64{-2.1, -1.9, -2.0}
	res, ok := CrossoverAnalysis(ab, ba)
	if !ok {
		t.Fatal("CrossoverAnalysis returned false")
	}
	if math.Abs(res.TreatmentEstimate-10.0) > 1e-6 {
		t.Fatalf("treatment = %v, want 10", res.TreatmentEstimate)
	}
	if math.Abs(res.PeriodEffect-12.0) > 1e-6 {
		t.Fatalf("period = %v, want 12", res.PeriodEffect)
	}
	if !res.Separable || !res.TreatmentSeparable || !res.PeriodEffectDetected {
		t.Fatalf("expected separable treatment and period effect: %+v", res)
	}
	if res.TreatmentCILow == nil || *res.TreatmentCILow <= 9.5 || *res.TreatmentCIHigh >= 10.5 {
		t.Fatalf("unexpected treatment CI: [%v, %v]", res.TreatmentCILow, res.TreatmentCIHigh)
	}

	// Unbalanced sequences still stay unbiased; n=1 per sequence is not separable.
	unbal, ok := CrossoverAnalysis([]float64{22.0, 22.0}, []float64{-2.0})
	if !ok || math.Abs(unbal.TreatmentEstimate-10.0) > 1e-6 || unbal.Separable {
		t.Fatalf("unbalanced crossover = %+v, ok=%v", unbal, ok)
	}
	if _, ok := CrossoverAnalysis(nil, ba); ok {
		t.Fatal("empty sequence must fail")
	}
	if _, ok := CrossoverAnalysis([]float64{math.NaN()}, ba); ok {
		t.Fatal("NaN input must fail")
	}
}

func TestExactPairedPermutationAndSeparability(t *testing.T) {
	// All-positive n=6: two-sided exact p = 2/64 = 0.03125, separable=true.
	p6, sep6 := ExactPairedPermutation([]float64{1, 2, 3, 4, 5, 6})
	if !sep6 || math.Abs(p6-0.03125) > 1e-6 {
		t.Fatalf("n=6 p=%v sep=%v, want 0.03125 / true", p6, sep6)
	}
	// All-positive n=5: min achievable two-sided p = 2/32 = 0.0625, separable=false.
	p5, sep5 := ExactPairedPermutation([]float64{1, 2, 3, 4, 5})
	if sep5 || math.Abs(p5-0.0625) > 1e-6 {
		t.Fatalf("n=5 p=%v sep=%v, want 0.0625 / false", p5, sep5)
	}
	// 3 non-zero diffs padded with 3 exact zeros must stay non-separable.
	pZero, sepZero := ExactPairedPermutation([]float64{1, 2, 3, 0, 0, 0})
	if sepZero || math.Abs(pZero-0.25) > 1e-6 {
		t.Fatalf("zero-padded n=6 p=%v sep=%v, want 0.25 / false", pZero, sepZero)
	}
	// Symmetric balanced diffs summing to zero: p = 1.
	if pZeroSum, _ := ExactPairedPermutation([]float64{2, -2, 3, -3, 1, -1}); pZeroSum != 1 {
		t.Fatalf("zero-sum diffs p = %v, want 1", pZeroSum)
	}
	// Guard bounds: n=0 and n=21 refuse.
	if _, sep := ExactPairedPermutation(nil); sep {
		t.Fatal("empty must not be separable")
	}
	if p, sep := ExactPairedPermutation(make([]float64, 21)); p != 1 || sep {
		t.Fatalf("n>20 = %v, %v", p, sep)
	}
}

func TestHodgesLehmannAndHolmAdjust(t *testing.T) {
	// Single extreme outlier leaves median of Walsh averages near core cluster.
	hl, ok := HodgesLehmann([]float64{10, 10.2, 9.8, 10.1, 1000})
	if !ok || hl < 9.9 || hl > 10.5 {
		t.Fatalf("HodgesLehmann = %v, ok=%v", hl, ok)
	}
	if _, ok := HodgesLehmann(nil); ok {
		t.Fatal("empty HodgesLehmann must fail")
	}
	if _, ok := HodgesLehmann([]float64{math.Inf(1)}); ok {
		t.Fatal("Inf HodgesLehmann must fail")
	}

	// Textbook Holm (1979) step-down example:
	// [0.01, 0.04, 0.03, 0.005] -> [0.03, 0.06, 0.06, 0.02].
	adj := HolmAdjust([]float64{0.01, 0.04, 0.03, 0.005})
	want := []float64{0.03, 0.06, 0.06, 0.02}
	for i := range want {
		if math.Abs(adj[i]-want[i]) > 1e-6 {
			t.Fatalf("HolmAdjust[%d] = %v, want %v (all=%v)", i, adj[i], want[i], adj)
		}
	}
	// Out-of-range / NaN inputs clamp conservatively to 1.
	bad := HolmAdjust([]float64{math.NaN(), 0.02})
	if math.Abs(bad[1]-0.04) > 1e-6 || bad[0] != 1 {
		t.Fatalf("HolmAdjust NaN sanitization = %v", bad)
	}
}
