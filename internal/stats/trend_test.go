package stats

import (
	"math"
	"testing"
)

func TestMonotonicTrendExactKendallTables(t *testing.T) {
	// Pinned against Kendall (1975) Table 1 exact two-sided probabilities:
	// n=4 strict monotone (S=6): p = 2/24 = 0.083333, separable=false.
	r4, ok := MonotonicTrend([]float64{10, 11, 12, 13})
	if !ok || !r4.ExactP || r4.Separable || r4.Direction != "none" || math.Abs(r4.PValue-0.083333) > 1e-5 {
		t.Fatalf("n=4 trend = %+v, ok=%v", r4, ok)
	}
	// n=5 strict decreasing (S=-10): p = 2/120 = 0.016667, direction=decreasing.
	r5dec, ok := MonotonicTrend([]float64{50, 48, 46, 44, 42})
	if !ok || !r5dec.ExactP || !r5dec.Separable || r5dec.Direction != "decreasing" ||
		math.Abs(r5dec.PValue-0.016667) > 1e-5 || math.Abs(r5dec.TheilSenSlope-(-2.0)) > 1e-6 {
		t.Fatalf("n=5 dec trend = %+v, ok=%v", r5dec, ok)
	}
	// n=5 with one inversion (S=8): p = 10/120 = 0.083333, direction=none.
	r5one, _ := MonotonicTrend([]float64{1, 3, 2, 4, 5})
	if r5one.KendallS != 8 || math.Abs(r5one.PValue-0.083333) > 1e-5 || r5one.Direction != "none" {
		t.Fatalf("n=5 S=8 trend = %+v", r5one)
	}
	// n=6 strict increasing (S=15): p = 2/720 = 0.002778; S=13: p = 12/720 = 0.016667.
	r6, _ := MonotonicTrend([]float64{1, 2, 3, 4, 5, 6})
	if r6.KendallS != 15 || math.Abs(r6.PValue-0.002778) > 1e-5 || r6.Direction != "increasing" {
		t.Fatalf("n=6 S=15 = %+v", r6)
	}
	r6inv, _ := MonotonicTrend([]float64{1, 3, 2, 4, 5, 6})
	if r6inv.KendallS != 13 || math.Abs(r6inv.PValue-0.016667) > 1e-5 || r6inv.Direction != "increasing" {
		t.Fatalf("n=6 S=13 = %+v", r6inv)
	}
}

func TestMonotonicTrendTiesLargeNAndTheilSenRobustness(t *testing.T) {
	// Thermal throttle pattern over 12 steps with an isolated momentary spike:
	// monotonic downward slope ~ -1 tok/s per step.
	xs := []float64{50, 49, 48, 80, 46, 45, 44, 43, 42, 41, 40, 39}
	res, ok := MonotonicTrend(xs)
	if !ok || res.ExactP || !res.Separable || res.Direction != "decreasing" {
		t.Fatalf("n=12 thermal drift = %+v, ok=%v", res, ok)
	}
	if res.TheilSenSlope < -1.15 || res.TheilSenSlope > -0.85 {
		t.Fatalf("TheilSen slope disturbed by spike: %v", res.TheilSenSlope)
	}
	// Constant series: tau_b=0, p=1, separable=false, direction=none.
	flat, ok := MonotonicTrend([]float64{10, 10, 10, 10, 10, 10})
	if !ok || flat.Separable || flat.Direction != "none" || flat.PValue != 1 || flat.TauB != 0 {
		t.Fatalf("flat series = %+v, ok=%v", flat, ok)
	}
	// Reject n<3 or non-finite values.
	if _, ok := MonotonicTrend([]float64{1, 2}); ok {
		t.Fatal("n<3 must fail")
	}
	if _, ok := MonotonicTrend([]float64{1, 2, math.NaN(), 4, 5}); ok {
		t.Fatal("NaN must fail")
	}
}
