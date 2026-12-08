package stats

import (
	"errors"
	"math"
)

const (
	// MinimumComparisonRepeats and MaximumComparisonRepeats are the repeat
	// window a configuration confirmation will seal. The preflight refuses
	// outside it rather than naming a repeat count the plan cannot carry.
	MinimumComparisonRepeats = 3
	MaximumComparisonRepeats = 20

	// DefaultSeparationPowerTarget is the default probability that the
	// non-overlapping 95% Student-t interval rule separates two candidates
	// whose true means differ by the declared gap.
	DefaultSeparationPowerTarget = 0.80

	// AdverseCVMultiplier scales a single observed CV to illustrate an adverse
	// asymmetric-noise sensitivity case (e.g. 5% vs 8%) when only one route's
	// noise was measured and equal noise is otherwise assumed.
	AdverseCVMultiplier = 1.6

	chiQuadratureNodes = 64
)

// MeanSeparationOptions configures a confirmation separation-power calculation.
// Either CV (equal noise assumed across both candidates) or both CVLow and
// CVHigh (route-matched CVs for the lower and higher true means) must be positive.
type MeanSeparationOptions struct {
	CV               float64
	CVLow            float64
	CVHigh           float64
	Ratio            float64
	Repeats          int
	TargetPower      float64
	PriorSampleCount int
}

// MeanSeparation is the pre-data power calculation for the non-overlapping 95%
// Student-t interval rule used for a timed confirmation objective. It reports
// the probability that the realized intervals separate when the true gap equals
// the declared gap, not that the declared gap was observed.
type MeanSeparation struct {
	Separable          bool    `json:"separable"`
	Repeats            int     `json:"repeats"`
	RequiredRepeats    int     `json:"required_repeats"`
	HalfWidth          float64 `json:"half_width"`
	Ratio              float64 `json:"ratio"`
	CV                 float64 `json:"cv"`
	OtherCV            float64 `json:"other_cv,omitempty"`
	EqualCVAssumed     bool    `json:"equal_cv_assumed"`
	Probability        float64 `json:"separation_probability"`
	TargetPower        float64 `json:"target_power"`
	UpperCV            float64 `json:"upper_cv_95,omitempty"`
	UpperProbability   float64 `json:"upper_cv_separation_probability,omitempty"`
	AdverseOtherCV     float64 `json:"adverse_other_cv,omitempty"`
	AdverseProbability float64 `json:"adverse_separation_probability,omitempty"`
}

// SampleCV is the coefficient of variation of a repeated measurement.
// It uses the same rounded mean and sample standard deviation that a
// performance observation stores, so this preflight and a later t interval
// describe one summary. Zero means unmeasured: fewer than two finite samples,
// a non-positive mean, or no spread. Zero is not perfect precision.
func SampleCV(samples []float64) float64 {
	summary := MeanSD(samples)
	if !summary.Valid() || summary.Mean <= 0 {
		return 0
	}
	return summary.SD / summary.Mean
}

// PredictMeanSeparation reports whether a planned repeat count reaches the
// default 0.80 separation probability for the non-overlapping 95% Student-t
// interval rule when both candidates share the measured coefficient of
// variation cv and their true means differ by ratio (higher / lower, so 1.08
// is an eight percent gap).
//
// A non-positive cv is unmeasured. A ratio at or below 1 names no difference.
// The 1.6 percent figure in the roadmap is one device's observation and is
// not a default here.
func PredictMeanSeparation(cv, ratio float64, repeats int) (MeanSeparation, error) {
	return PredictMeanSeparationWithOptions(MeanSeparationOptions{
		CV:          cv,
		Ratio:       ratio,
		Repeats:     repeats,
		TargetPower: DefaultSeparationPowerTarget,
	})
}

// PredictMeanSeparationWithOptions computes separation power under equal or
// unequal candidate CVs, an optional custom target power, and optional
// sensitivity estimates (one-sided 95% upper SD bound from prior degrees of
// freedom, and an adverse unequal-CV case when equal noise is assumed).
func PredictMeanSeparationWithOptions(opts MeanSeparationOptions) (MeanSeparation, error) {
	cvLow, cvHigh, equalAssumed, err := resolveOptionCVs(opts)
	if err != nil {
		return MeanSeparation{}, err
	}
	if math.IsNaN(opts.Ratio) || math.IsInf(opts.Ratio, 0) || opts.Ratio <= 1 {
		return MeanSeparation{}, errors.New("declared mean ratio must be greater than 1")
	}
	if opts.Repeats < MinimumComparisonRepeats || opts.Repeats > MaximumComparisonRepeats {
		return MeanSeparation{}, errors.New("repeat count is outside the supported comparison budget")
	}
	target := opts.TargetPower
	if target == 0 {
		target = DefaultSeparationPowerTarget
	}
	if math.IsNaN(target) || math.IsInf(target, 0) || target <= 0 || target >= 1 {
		return MeanSeparation{}, errors.New("target separation power must be strictly between 0 and 1")
	}

	prob, err := SeparationProbability(cvLow, cvHigh, opts.Ratio, opts.Repeats)
	if err != nil {
		return MeanSeparation{}, err
	}
	half, _ := relativeHalfWidth(math.Max(cvLow, cvHigh), opts.Repeats)
	result := MeanSeparation{
		Separable:       prob >= target,
		Repeats:         opts.Repeats,
		RequiredRepeats: requiredRepeatsPower(cvLow, cvHigh, opts.Ratio, target),
		HalfWidth:       half,
		Ratio:           opts.Ratio,
		CV:              cvLow,
		EqualCVAssumed:  equalAssumed,
		Probability:     round(prob, 4),
		TargetPower:     target,
	}
	if !equalAssumed {
		result.OtherCV = cvHigh
	} else {
		adverseCV := cvLow * AdverseCVMultiplier
		if advProb, advErr := SeparationProbability(cvLow, adverseCV, opts.Ratio, opts.Repeats); advErr == nil {
			result.AdverseOtherCV = round(adverseCV, 6)
			result.AdverseProbability = round(advProb, 4)
		}
	}
	attachUpperCVSensitivity(&result, cvLow, cvHigh, equalAssumed, opts)
	return result, nil
}

func attachUpperCVSensitivity(result *MeanSeparation, cvLow, cvHigh float64, equalAssumed bool, opts MeanSeparationOptions) {
	if opts.PriorSampleCount < 2 {
		return
	}
	upperLow, ok := CVUpperBound(cvLow, opts.PriorSampleCount)
	if !ok {
		return
	}
	upperHigh := upperLow
	if !equalAssumed {
		if u, okHigh := CVUpperBound(cvHigh, opts.PriorSampleCount); okHigh {
			upperHigh = u
		}
	}
	uProb, uErr := SeparationProbability(upperLow, upperHigh, opts.Ratio, opts.Repeats)
	if uErr != nil {
		return
	}
	result.UpperCV = round(math.Max(upperLow, upperHigh), 6)
	result.UpperProbability = round(uProb, 4)
}

func resolveOptionCVs(opts MeanSeparationOptions) (cvLow, cvHigh float64, equalAssumed bool, err error) {
	if opts.CVLow != 0 || opts.CVHigh != 0 {
		if !positiveFinite(opts.CVLow) || !positiveFinite(opts.CVHigh) {
			return 0, 0, false, errors.New("both route coefficients of variation must be positive and finite")
		}
		return opts.CVLow, opts.CVHigh, false, nil
	}
	if !positiveFinite(opts.CV) {
		return 0, 0, false, errors.New("coefficient of variation is unmeasured")
	}
	return opts.CV, opts.CV, true, nil
}

// SeparationProbability computes the exact probability that two independent
// normal samples of size repeats with true means 1 and ratio (ratio > 1) and
// coefficients of variation cvLow (for the lower mean) and cvHigh (for the
// higher mean) yield non-overlapping 95% Student-t intervals in the true
// direction: Xbar_high - t*S_high/sqrt(n) > Xbar_low + t*S_low/sqrt(n).
//
// By Cochran's theorem, Xbar_high - Xbar_low is normal and independent of the
// two sample standard deviations, whose scaled distributions are Chi(n-1).
// The probability is therefore a smooth 2D integral over two independent
// Chi(n-1) variables of a normal tail, evaluated deterministically on a fixed
// midpoint grid with no external dependencies.
func SeparationProbability(cvLow, cvHigh, ratio float64, repeats int) (float64, error) {
	if !positiveFinite(cvLow) || !positiveFinite(cvHigh) {
		return 0, errors.New("coefficient of variation is unmeasured")
	}
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 1 {
		return 0, errors.New("declared mean ratio must be greater than 1")
	}
	if repeats < MinimumComparisonRepeats || repeats > MaximumComparisonRepeats {
		return 0, errors.New("repeat count is outside the supported comparison budget")
	}

	df := float64(repeats - 1)
	sigmaLow := cvLow
	sigmaHigh := cvHigh * ratio
	denom := math.Hypot(sigmaLow, sigmaHigh)
	tCrit := TCrit975(df)
	sqrtN := math.Sqrt(float64(repeats))
	sqrtDF := math.Sqrt(df)

	deltaScaled := sqrtN * (ratio - 1) / denom
	aCoeff := tCrit * sigmaHigh / (sqrtDF * denom)
	bCoeff := tCrit * sigmaLow / (sqrtDF * denom)

	xs, ws := chiQuadrature(df, chiQuadratureNodes)
	invSqrt2 := 1.0 / math.Sqrt2
	var total float64
	for i, xi := range xs {
		wi := ws[i]
		if wi == 0 {
			continue
		}
		ax := aCoeff*xi - deltaScaled
		var row float64
		for j, yj := range xs {
			wj := ws[j]
			if wj == 0 {
				continue
			}
			z := ax + bCoeff*yj
			row += wj * 0.5 * math.Erfc(z*invSqrt2)
		}
		total += wi * row
	}
	if total < 0 {
		total = 0
	}
	if total > 1 {
		total = 1
	}
	return total, nil
}

func chiQuadrature(df float64, nodes int) ([]float64, []float64) {
	xMax := math.Sqrt(df) + 8.5
	h := xMax / float64(nodes)
	lg, _ := math.Lgamma(df / 2)
	logNorm := (1-df/2)*math.Ln2 - lg

	xs := make([]float64, nodes)
	ws := make([]float64, nodes)
	var sumW float64
	for i := range nodes {
		x := (float64(i) + 0.5) * h
		xs[i] = x
		logP := logNorm + (df-1)*math.Log(x) - 0.5*x*x
		if logP > -700 {
			w := math.Exp(logP) * h
			ws[i] = w
			sumW += w
		}
	}
	if sumW > 0 {
		for i := range ws {
			ws[i] /= sumW
		}
	}
	return xs, ws
}

// CVUpperBound returns the one-sided 95% upper bound on the coefficient of
// variation obtained by replacing the sample SD with its one-sided 95% upper
// confidence bound s * sqrt(df / chi2_{0.05, df}) while holding the prior mean
// fixed. It is a sensitivity bound for SD uncertainty, not an exact joint CI
// for CV.
func CVUpperBound(cv float64, sampleCount int) (float64, bool) {
	if !positiveFinite(cv) || sampleCount < 2 {
		return 0, false
	}
	df := sampleCount - 1
	q, ok := chi2LowerQuantile(df, 0.05)
	if !ok || q <= 0 {
		return 0, false
	}
	bound := cv * math.Sqrt(float64(df)/q)
	if !positiveFinite(bound) {
		return 0, false
	}
	return bound, true
}

func chi2LowerQuantile(df int, p float64) (float64, bool) {
	if df < 1 || math.IsNaN(p) || p <= 0 || p >= 1 {
		return 0, false
	}
	a := float64(df) / 2.0
	lo := 0.0
	hi := float64(df)
	for regularizedGammaP(a, hi/2.0) < p {
		hi *= 2
		if math.IsInf(hi, 0) {
			return 0, false
		}
	}
	for range 80 {
		mid := 0.5 * (lo + hi)
		if regularizedGammaP(a, mid/2.0) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi), true
}

// regularizedGammaP evaluates the regularized lower incomplete gamma function
// P(a, x) = (1 / Gamma(a)) * integral_0^x t^{a-1} e^{-t} dt for a > 0, x >= 0.
func regularizedGammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x < a+1 {
		return gammaSeriesP(a, x)
	}
	return 1 - gammaContinuedFractionQ(a, x)
}

func gammaSeriesP(a, x float64) float64 {
	const (
		maxIter = 200
		eps     = 1e-14
	)
	lg, _ := math.Lgamma(a)
	ap := a
	term := 1.0 / a
	sum := term
	for range maxIter {
		ap++
		term *= x / ap
		sum += term
		if math.Abs(term) < math.Abs(sum)*eps {
			break
		}
	}
	return sum * math.Exp(-x+a*math.Log(x)-lg)
}

func gammaContinuedFractionQ(a, x float64) float64 {
	const (
		maxIter = 200
		eps     = 1e-14
		fpMin   = 1e-300
	)
	lg, _ := math.Lgamma(a)
	b := x + 1 - a
	c := 1.0 / fpMin
	d := 1.0 / b
	h := d
	for i := 1; i <= maxIter; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = b + an/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		del := d * c
		h *= del
		if math.Abs(del-1.0) < eps {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lg) * h
}

func requiredRepeatsPower(cvLow, cvHigh, ratio, target float64) int {
	for n := MinimumComparisonRepeats; n <= MaximumComparisonRepeats; n++ {
		prob, err := SeparationProbability(cvLow, cvHigh, ratio, n)
		if err == nil && prob >= target {
			return n
		}
	}
	return 0
}

func relativeHalfWidth(cv float64, repeats int) (float64, bool) {
	if repeats < 2 || !positiveFinite(cv) {
		return 0, false
	}
	half := TCrit975(float64(repeats-1)) * cv / math.Sqrt(float64(repeats))
	if math.IsNaN(half) || math.IsInf(half, 0) || half <= 0 || half >= 1 {
		return half, false
	}
	return half, true
}

func positiveFinite(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
