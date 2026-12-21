package stats

import (
	"math"
	"sort"
)

const (
	maxExactKendallN    = 10
	maxTheilSenInputs   = 2000
	trendSignificanceP  = 0.05
	minSeparableTrendNs = 5
)

// TrendResult holds Mann-Kendall monotonic trend evidence paired with the
// robust Theil-Sen (1950 / 1968) median slope estimator over an ordered series.
// Because exact permutation probabilities require n >= 5 to cross alpha = 0.05
// (min two-sided p at n=4 is 2/24 = 0.0833), Separable is false when n < 5 or
// all values are identical.
type TrendResult struct {
	N             int      `json:"n"`
	KendallS      int      `json:"kendall_s"`
	TauB          float64  `json:"tau_b"`
	PValue        float64  `json:"p_value"`
	Separable     bool     `json:"separable"`
	ExactP        bool     `json:"exact_p"`
	TheilSenSlope float64  `json:"theil_sen_slope"`
	TotalDriftPct *float64 `json:"total_drift_pct,omitempty"`
	Direction     string   `json:"direction"` // "increasing" | "decreasing" | "none"
}

// MonotonicTrend evaluates ordered observations xs for monotonic drift using
// exact Mann-Kendall counts (exact permutation p for tie-free n <= 10, tie-
// corrected normal approximation with continuity correction otherwise) and the
// Theil-Sen median pairwise slope.
func MonotonicTrend(xs []float64) (TrendResult, bool) {
	n := len(xs)
	if n < 3 || n > maxTheilSenInputs || !allFinite(xs) {
		return TrendResult{}, false
	}
	s, slopes := kendallSAndSlopes(xs)
	ties, varS, tauDenom := tieSummary(xs)
	tauB := 0.0
	if tauDenom > 0 {
		tauB = float64(s) / tauDenom
	}
	p, exactP := kendallPValue(n, s, ties, varS)
	slope := medianInPlace(slopes)
	res := TrendResult{
		N:             n,
		KendallS:      s,
		TauB:          round(tauB, 4),
		PValue:        round(p, 6),
		Separable:     n >= minSeparableTrendNs && tauDenom > 0,
		ExactP:        exactP,
		TheilSenSlope: round(slope, 6),
		Direction:     "none",
	}
	if med := Median(xs); med > 0 {
		drift := round(slope*float64(n-1)/med*100, 2)
		res.TotalDriftPct = floatPtr(drift)
	}
	if res.Separable && res.PValue < trendSignificanceP {
		if s > 0 {
			res.Direction = "increasing"
		} else if s < 0 {
			res.Direction = "decreasing"
		}
	}
	return res, true
}

func kendallSAndSlopes(xs []float64) (s int, slopes []float64) {
	n := len(xs)
	slopes = make([]float64, 0, n*(n-1)/2)
	for i := range n {
		for j := i + 1; j < n; j++ {
			diff := xs[j] - xs[i]
			slopes = append(slopes, diff/float64(j-i))
			if diff > 0 {
				s++
			} else if diff < 0 {
				s--
			}
		}
	}
	return s, slopes
}

func tieSummary(xs []float64) (ties []int, varS, tauDenom float64) {
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	tieAdj := 0.0
	tiePairs := 0.0
	for i := 0; i < len(sorted); {
		j := i + 1
		for j < len(sorted) && sorted[j] == sorted[i] {
			j++
		}
		if t := j - i; t > 1 {
			ties = append(ties, t)
			ft := float64(t)
			tieAdj += ft * (ft - 1) * (2*ft + 5)
			tiePairs += ft * (ft - 1) / 2
		}
		i = j
	}
	fn := float64(len(xs))
	totalPairs := fn * (fn - 1) / 2
	varS = (fn*(fn-1)*(2*fn+5) - tieAdj) / 18.0
	if dx := totalPairs - tiePairs; dx > 0 {
		tauDenom = math.Sqrt(dx * totalPairs)
	}
	return ties, varS, tauDenom
}

func kendallPValue(n, s int, ties []int, varS float64) (p float64, exact bool) {
	if len(ties) == 0 && n <= maxExactKendallN {
		return exactKendallP(n, s), true
	}
	if s == 0 || varS <= 0 {
		return 1, false
	}
	absS := math.Abs(float64(s))
	if absS <= 1 {
		return 1, false
	}
	z := (absS - 1) / math.Sqrt(varS)
	return math.Min(1, math.Erfc(z/math.Sqrt2)), false
}

// exactKendallP computes the two-sided null tail probability via the inversion-
// count generating function prod_{k=1..n} sum_{j=0..k-1} z^j.
func exactKendallP(n, s int) float64 {
	if s == 0 {
		return 1
	}
	if s < 0 {
		s = -s
	}
	poly := []int64{1}
	total := int64(1)
	for k := 2; k <= n; k++ {
		total *= int64(k)
		next := make([]int64, len(poly)+k-1)
		running := int64(0)
		for idx := range next {
			if idx < len(poly) {
				running += poly[idx]
			}
			if idx >= k {
				running -= poly[idx-k]
			}
			next[idx] = running
		}
		poly = next
	}
	maxS := n * (n - 1) / 2
	tailIdx := (maxS - s) / 2
	var tailSum int64
	for idx := 0; idx <= tailIdx && idx < len(poly); idx++ {
		tailSum += poly[idx]
	}
	return math.Min(1, 2*float64(tailSum)/float64(total))
}

func medianInPlace(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	mid := len(xs) / 2
	if len(xs)%2 == 1 {
		return xs[mid]
	}
	return 0.5 * (xs[mid-1] + xs[mid])
}
