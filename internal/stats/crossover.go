package stats

import (
	"math"
	"sort"
)

const (
	// maxExactPermutationSamples caps exact 2^n enumeration at n=20
	// (2^(n-1) = 524,288 recursive leaf evaluations under symmetry).
	maxExactPermutationSamples = 20

	// maxWalshInputs caps O(n^2) Walsh-average allocation safely.
	maxWalshInputs = 2000
)

// CrossoverResult holds the Hills-Armitage (1979) 2x2 crossover decomposition
// of a counterbalanced AB / BA experiment where every observation is D = B - A.
// In sequence AB, D_AB estimates treatment + period drift; in sequence BA,
// D_BA estimates treatment - period drift. Combining the sequence means
// separates genuine B - A difference from period/thermal drift even when the
// sequence sizes differ or period drift inflates pooled variance.
type CrossoverResult struct {
	TreatmentEstimate    float64  `json:"treatment_estimate"`
	TreatmentCILow       *float64 `json:"treatment_ci_low,omitempty"`
	TreatmentCIHigh      *float64 `json:"treatment_ci_high,omitempty"`
	PeriodEffect         float64  `json:"period_effect"`
	PeriodCILow          *float64 `json:"period_ci_low,omitempty"`
	PeriodCIHigh         *float64 `json:"period_ci_high,omitempty"`
	ABCount              int      `json:"ab_count"`
	BACount              int      `json:"ba_count"`
	Separable            bool     `json:"separable"`
	TreatmentSeparable   bool     `json:"treatment_separable"`
	PeriodEffectDetected bool     `json:"period_effect_detected"`
}

// CrossoverAnalysis computes the Hills-Armitage (1979) two-sequence estimator
// for treatment (B - A) and period (second - first) effects with Welch t 95%
// confidence intervals when both sequences contain at least two clean rounds.
func CrossoverAnalysis(abDiffs, baDiffs []float64) (CrossoverResult, bool) {
	if len(abDiffs) == 0 || len(baDiffs) == 0 || !allFinite(abDiffs) || !allFinite(baDiffs) {
		return CrossoverResult{}, false
	}
	meanAB, varAB := meanAndSampleVar(abDiffs)
	meanBA, varBA := meanAndSampleVar(baDiffs)
	treat := 0.5 * (meanAB + meanBA)
	period := 0.5 * (meanAB - meanBA)
	res := CrossoverResult{
		TreatmentEstimate: round(treat, 6),
		PeriodEffect:      round(period, 6),
		ABCount:           len(abDiffs),
		BACount:           len(baDiffs),
	}
	if len(abDiffs) < 2 || len(baDiffs) < 2 {
		return res, true
	}
	se := 0.5 * math.Sqrt(varAB/float64(len(abDiffs))+varBA/float64(len(baDiffs)))
	df := WelchDF(math.Sqrt(varAB), len(abDiffs), math.Sqrt(varBA), len(baDiffs))
	half := TCrit975(df) * se
	tLo, tHi := round(treat-half, 6), round(treat+half, 6)
	pLo, pHi := round(period-half, 6), round(period+half, 6)
	res.TreatmentCILow, res.TreatmentCIHigh = floatPtr(tLo), floatPtr(tHi)
	res.PeriodCILow, res.PeriodCIHigh = floatPtr(pLo), floatPtr(pHi)
	res.Separable = true
	res.TreatmentSeparable = tLo > 0 || tHi < 0
	res.PeriodEffectDetected = pLo > 0 || pHi < 0
	return res, true
}

// HodgesLehmann returns the Hodges-Lehmann (1963) location estimator: the
// median of all n(n+1)/2 pairwise Walsh averages (d_i + d_j)/2 for i <= j.
// Its 29% breakdown point resists single-round cold-start or scheduler spikes
// without discarding clean structure.
func HodgesLehmann(diffs []float64) (float64, bool) {
	n := len(diffs)
	if n == 0 || n > maxWalshInputs || !allFinite(diffs) {
		return 0, false
	}
	walsh := make([]float64, 0, n*(n+1)/2)
	for i := range n {
		for j := i; j < n; j++ {
			walsh = append(walsh, 0.5*(diffs[i]+diffs[j]))
		}
	}
	sort.Float64s(walsh)
	mid := len(walsh) / 2
	med := walsh[mid]
	if len(walsh)%2 == 0 {
		med = 0.5 * (walsh[mid-1] + walsh[mid])
	}
	return round(med, 6), true
}

// ExactPairedPermutation evaluates Fisher's exact two-sided randomization test
// (Pitman 1937) over all sign assignments of non-zero paired differences.
// Non-zero sample counts below 6 cannot reach p < 0.05 because the smallest
// achievable two-sided p-value is 2^(1-n), so separable is false for n < 6
// or n > 20.
func ExactPairedPermutation(diffs []float64) (pExact float64, separable bool) {
	if len(diffs) == 0 || len(diffs) > maxExactPermutationSamples || !allFinite(diffs) {
		return 1, false
	}
	obsSum, sumAbs := 0.0, 0.0
	absVals := make([]float64, 0, len(diffs))
	for _, d := range diffs {
		obsSum += d
		if d != 0 {
			a := math.Abs(d)
			absVals = append(absVals, a)
			sumAbs += a
		}
	}
	nEff := len(absVals)
	if nEff == 0 {
		return 1, false
	}
	if obsSum == 0 {
		return 1, nEff >= 6
	}
	obsAbs := math.Abs(obsSum)
	tol := 1e-12 * sumAbs
	extreme := countSymmetricSignFlips(absVals, 1, absVals[0], obsAbs-tol) * 2
	p := float64(extreme) / math.Exp2(float64(nEff))
	if p > 1 {
		p = 1
	}
	return round(p, 6), nEff >= 6
}

func countSymmetricSignFlips(absVals []float64, idx int, sum, target float64) uint64 {
	if idx == len(absVals) {
		if math.Abs(sum) >= target {
			return 1
		}
		return 0
	}
	v := absVals[idx]
	return countSymmetricSignFlips(absVals, idx+1, sum+v, target) +
		countSymmetricSignFlips(absVals, idx+1, sum-v, target)
}

// HolmAdjust applies Holm's (1979) step-down family-wise error-rate correction
// to a family of p-values under arbitrary dependence between hypotheses.
func HolmAdjust(pValues []float64) []float64 {
	m := len(pValues)
	if m == 0 {
		return nil
	}
	clean := make([]float64, m)
	order := make([]int, m)
	for i, p := range pValues {
		if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
			clean[i] = 1
		} else {
			clean[i] = p
		}
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return clean[order[i]] < clean[order[j]]
	})
	out := make([]float64, m)
	runningMax := 0.0
	for rank, idx := range order {
		scaled := math.Min(1.0, float64(m-rank)*clean[idx])
		if scaled > runningMax {
			runningMax = scaled
		}
		out[idx] = round(runningMax, 6)
	}
	return out
}

func allFinite(xs []float64) bool {
	for _, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

func meanAndSampleVar(xs []float64) (mean, variance float64) {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	mean = sum / float64(len(xs))
	if len(xs) < 2 {
		return mean, 0
	}
	ss := 0.0
	for _, x := range xs {
		d := x - mean
		ss += d * d
	}
	return mean, ss / float64(len(xs)-1)
}

func floatPtr(v float64) *float64 { return &v }
