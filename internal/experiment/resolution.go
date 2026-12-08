package experiment

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/stats"
)

// TimedObjective reports whether a confirmation winner for this metric is
// decided by non-overlapping t intervals. Exact byte metrics are not.
func TimedObjective(metric string) bool {
	_, _, ok := metricObservation(metric)
	return ok
}

// VariationEvidence binds one sealed prior result's coefficient of variation
// and sample count (degrees of freedom = SampleCount - 1) for confirmation
// budget preflight. It records provenance and conditions without implying
// another route or device shares the same spread.
type VariationEvidence struct {
	Metric         string  `json:"metric"`
	CV             float64 `json:"cv"`
	SampleCount    int     `json:"sample_count"`
	EvidenceSHA256 string  `json:"evidence_sha256,omitempty"`
	RunID          string  `json:"run_id,omitempty"`
	Model          string  `json:"model,omitempty"`
	ContextTokens  int     `json:"context_tokens,omitempty"`
}

// ConfirmationBudget seals the pre-inference power calculation for a timed
// confirmation objective, including whether equal noise was assumed across
// routes and sensitivity to SD estimation uncertainty and unequal noise.
type ConfirmationBudget struct {
	Metric                string              `json:"metric"`
	DeclaredGap           float64             `json:"declared_gap"`
	TargetPower           float64             `json:"target_power"`
	SeparationProbability float64             `json:"separation_probability"`
	EqualCVAssumed        bool                `json:"equal_cv_assumed"`
	Sources               []VariationEvidence `json:"sources"`
	UpperCV95             *float64            `json:"upper_cv_95,omitempty"`
	UpperCVProbability    *float64            `json:"upper_cv_separation_probability,omitempty"`
	UpperCVAssumption     string              `json:"upper_cv_assumption,omitempty"`
	AdverseOtherCV        *float64            `json:"adverse_other_cv,omitempty"`
	AdverseProbability    *float64            `json:"adverse_separation_probability,omitempty"`
	AdverseAssumption     string              `json:"adverse_assumption,omitempty"`
}

// ClaimableVariation reads the coefficient of variation for metric from one
// claimable sealed result. A display-only or descriptive observation stays
// unmeasured. The value is this result's spread, not a license to treat
// another device or context as the same noise.
func ClaimableVariation(result *record.Record, metric string) (float64, error) {
	summary, err := ClaimableVariationSummary(result, metric)
	if err != nil {
		return 0, err
	}
	return summary.CV, nil
}

// ClaimableVariationSummary reads the coefficient of variation, sample count,
// and sealed provenance for metric from one claimable sealed result.
func ClaimableVariationSummary(result *record.Record, metric string) (VariationEvidence, error) {
	if result == nil {
		return VariationEvidence{}, errors.New("noise source is unavailable")
	}
	if issue := result.EvidenceIntegrityIssue(); issue != "" {
		return VariationEvidence{}, fmt.Errorf("noise source is not claimable: %s", issue)
	}
	report, err := analysis.FromRecord(result)
	if err != nil {
		return VariationEvidence{}, err
	}
	cv, sampleCount, err := variationDetails(report, metric)
	if err != nil {
		return VariationEvidence{}, err
	}
	ev := VariationEvidence{
		Metric:        metric,
		CV:            cv,
		SampleCount:   sampleCount,
		RunID:         result.StableRunID(),
		Model:         result.Model,
		ContextTokens: result.NumCtx,
	}
	if result.Completion != nil {
		ev.EvidenceSHA256 = result.Completion.EvidenceSHA256
	}
	return ev, nil
}

// Variation reads cv from a report that already passed claim checks. The
// samples have to be present: a stored standard deviation without them is
// not reused.
func Variation(report analysis.Report, metric string) (float64, error) {
	cv, _, err := variationDetails(report, metric)
	return cv, err
}

func variationDetails(report analysis.Report, metric string) (float64, int, error) {
	pick, claim, ok := metricObservation(metric)
	if !ok {
		return 0, 0, errors.New("objective metric has no repeated-mean interval")
	}
	observation := pick(report.Performance)
	if observation.Status != analysis.StatusAvailable || !analysis.Supports(observation, claim) {
		return 0, 0, errors.New("noise source does not establish this metric")
	}
	if observation.SampleCount != len(observation.Samples) {
		return 0, 0, errors.New("noise source sample count does not match its samples")
	}
	cv := stats.SampleCV(observation.Samples)
	if !positiveCV(cv) {
		return 0, 0, errors.New("noise source coefficient of variation is unmeasured")
	}
	return cv, observation.SampleCount, nil
}

// EvaluateConfirmationBudget runs the separation-power preflight for one
// (shared-CV assumed) or two (route-matched) noise observations and returns
// both the stats calculation and the sealable ConfirmationBudget.
func EvaluateConfirmationBudget(metric string, gap float64, repeats int, primary VariationEvidence, secondary *VariationEvidence) (stats.MeanSeparation, ConfirmationBudget, error) {
	opts := stats.MeanSeparationOptions{
		Ratio:            1 + gap,
		Repeats:          repeats,
		TargetPower:      stats.DefaultSeparationPowerTarget,
		PriorSampleCount: primary.SampleCount,
	}
	sources := []VariationEvidence{primary}
	if secondary != nil {
		opts.CVLow = primary.CV
		opts.CVHigh = secondary.CV
		if secondary.SampleCount > 0 && (opts.PriorSampleCount == 0 || secondary.SampleCount < opts.PriorSampleCount) {
			opts.PriorSampleCount = secondary.SampleCount
		}
		sources = append(sources, *secondary)
	} else {
		opts.CV = primary.CV
	}
	sep, err := stats.PredictMeanSeparationWithOptions(opts)
	if err != nil {
		return stats.MeanSeparation{}, ConfirmationBudget{}, err
	}
	budget := ConfirmationBudget{
		Metric:                metric,
		DeclaredGap:           gap,
		TargetPower:           sep.TargetPower,
		SeparationProbability: sep.Probability,
		EqualCVAssumed:        sep.EqualCVAssumed,
		Sources:               sources,
	}
	if sep.UpperCV > 0 {
		uCV, uProb := sep.UpperCV, sep.UpperProbability
		budget.UpperCV95 = &uCV
		budget.UpperCVProbability = &uProb
		budget.UpperCVAssumption = "one-sided 95% upper SD bound with prior mean held fixed; not an exact CV confidence bound"
	}
	if sep.EqualCVAssumed && sep.AdverseOtherCV > 0 {
		aCV, aProb := sep.AdverseOtherCV, sep.AdverseProbability
		budget.AdverseOtherCV = &aCV
		budget.AdverseProbability = &aProb
		budget.AdverseAssumption = "illustrative unequal-noise sensitivity assuming second route has 1.6x the observed CV"
	}
	return sep, budget, nil
}

// NoiseContext requires the sealed requested and effective context to be the
// confirmation's requested context. An unverified effective context cannot
// supply the variation for that plan.
func NoiseContext(result *record.Record, requested int) error {
	if result == nil || result.DeviceV2 == nil {
		return errors.New("noise source is missing fingerprint v2")
	}
	if result.NumCtx != requested || result.DeviceV2.Context.RequestedTokens != requested {
		return errors.New("noise source requested context differs from this confirmation")
	}
	effective := result.DeviceV2.Context.EffectiveTokens
	if effective == nil || *effective != requested {
		return errors.New("noise source effective context is unverified or differs from this confirmation")
	}
	return nil
}

// NoiseDevice requires the live fingerprint to be the one sealed in the
// noise result. A coefficient of variation does not travel across devices.
func NoiseDevice(live device.Fingerprint, result *record.Record) error {
	if result == nil || result.DeviceV2 == nil {
		return errors.New("noise source is missing fingerprint v2")
	}
	if !reflect.DeepEqual(live, result.DeviceV2.Device) {
		return errors.New("noise source device fingerprint differs from this confirmation")
	}
	return nil
}

func metricObservation(metric string) (func(analysis.Performance) analysis.PerformanceObservation, analysis.SupportClaim, bool) {
	switch metric {
	case "decode_tps":
		return func(p analysis.Performance) analysis.PerformanceObservation { return p.DecodeTPS },
			analysis.ClaimObservedDecode, true
	case "prefill_tps":
		return func(p analysis.Performance) analysis.PerformanceObservation { return p.PrefillTPS },
			analysis.ClaimUncachedPrefill, true
	case "request_ttft_seconds":
		return func(p analysis.Performance) analysis.PerformanceObservation { return p.TTFTSeconds },
			analysis.ClaimObservedRequestTTFT, true
	case "loaded_ttft_seconds":
		return func(p analysis.Performance) analysis.PerformanceObservation { return p.TTFTSeconds },
			analysis.ClaimLoadedUncachedTTFT, true
	default:
		return nil, "", false
	}
}

func positiveCV(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
