package experiment

import (
	"errors"
	"fmt"
	"math"
	randv2 "math/rand/v2"
	"strings"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/stats"
)

const (
	ABPlanSchema   = "fitr.experiment.ab.plan.v1"
	ABReportSchema = "fitr.experiment.ab.report.v1"
	minABRounds    = 2
	maxABRounds    = 20
)

type ABEndpointIdentity struct {
	Label          string `json:"label"`
	RuntimeBuild   string `json:"runtime_build,omitempty"`
	ArtifactDigest string `json:"artifact_digest"`
	ConfigDigest   string `json:"config_digest,omitempty"`
}

type ABPlan struct {
	Live          *TimingCondition      `json:"live,omitempty"`
	Schema        string                `json:"schema"`
	PlanSHA256    string                `json:"plan_sha256"`
	EndpointA     ABEndpointIdentity    `json:"endpoint_a"`
	EndpointB     ABEndpointIdentity    `json:"endpoint_b"`
	Depths        []int                 `json:"depths"`
	Rounds        int                   `json:"rounds"`
	Seed          uint64                `json:"seed"`
	RoundOrder    []string              `json:"round_order"` // counterbalanced "AB" / "BA"
	ExpectedBuild *device.ExpectedBuild `json:"expected_build,omitempty"`
}

// NewABPlan seals a counterbalanced interleaved two-endpoint runtime A/B plan
// (#149). Refuses differing artifact digests because comparing two different
// artifacts is a model comparison, not a runtime A/B comparison.
func NewABPlan(a, b ABEndpointIdentity, depths []int, rounds int, seed uint64) (ABPlan, error) {
	return NewABPlanWithExpectedBuild(a, b, depths, rounds, seed, nil)
}

// NewABPlanWithExpectedBuild seals an interleaved A/B plan with an optional
// operator ExpectedBuild declaration bound into the plan digest (#149).
func NewABPlanWithExpectedBuild(a, b ABEndpointIdentity, depths []int, rounds int, seed uint64, expected *device.ExpectedBuild) (ABPlan, error) {
	if strings.TrimSpace(a.ArtifactDigest) == "" || strings.TrimSpace(b.ArtifactDigest) == "" {
		return ABPlan{}, errors.New("both endpoints must declare a content-addressed artifact digest")
	}
	if a.ArtifactDigest != b.ArtifactDigest {
		return ABPlan{}, errors.New("artifact digests differ; A/B runtime comparison requires the exact same artifact digest on both endpoints")
	}
	if len(depths) == 0 || len(depths) > maxDepthTargets {
		return ABPlan{}, fmt.Errorf("A/B plan requires 1 to %d depths", maxDepthTargets)
	}
	for _, d := range depths {
		if d < 0 || d > maximumContextTokens {
			return ABPlan{}, errors.New("A/B depths must be non-negative token counts within bounds")
		}
	}
	if rounds < minABRounds || rounds > maxABRounds || rounds%2 != 0 {
		return ABPlan{}, fmt.Errorf("A/B rounds must be an even integer between %d and %d for counterbalancing", minABRounds, maxABRounds)
	}
	order := buildCounterbalancedOrder(rounds, seed)
	var expectedCopy *device.ExpectedBuild
	if expected != nil {
		cp := *expected
		cp.SystemInfoContains = append([]string(nil), expected.SystemInfoContains...)
		cp.SystemInfoAbsent = append([]string(nil), expected.SystemInfoAbsent...)
		expectedCopy = &cp
	}
	plan := ABPlan{
		Schema:        ABPlanSchema,
		EndpointA:     a,
		EndpointB:     b,
		Depths:        append([]int(nil), depths...),
		Rounds:        rounds,
		Seed:          seed,
		RoundOrder:    order,
		ExpectedBuild: expectedCopy,
	}
	digest, err := factorDigest("ab_plan", plan)
	if err != nil {
		return ABPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func buildCounterbalancedOrder(rounds int, seed uint64) []string {
	order := make([]string, rounds)
	for i := range rounds {
		if i < rounds/2 {
			order[i] = "AB"
		} else {
			order[i] = "BA"
		}
	}
	rng := randv2.New(randv2.NewPCG(seed, 0x9E3779B97F4A7C15))
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	return order
}

type ABRoundObservation struct {
	Round             int     `json:"round"`
	Depth             int     `json:"depth"`
	Order             string  `json:"order"` // "AB" | "BA"
	AValue            float64 `json:"a_value"`
	BValue            float64 `json:"b_value"`
	OtherEndpointIdle bool    `json:"other_endpoint_idle"`
}

type ABDepthComparison struct {
	Depth              int                    `json:"depth"`
	Rounds             int                    `json:"rounds"`
	MeanDiffBMinusA    float64                `json:"mean_diff_b_minus_a"`
	CILow              float64                `json:"ci_low"`
	CIHigh             float64                `json:"ci_high"`
	ABMeanDiff         float64                `json:"ab_order_mean_diff"`
	BAMeanDiff         float64                `json:"ba_order_mean_diff"`
	Crossover          *stats.CrossoverResult `json:"crossover,omitempty"`
	HodgesLehmannDiff  *float64               `json:"hodges_lehmann_diff,omitempty"`
	ExactPermP         *float64               `json:"exact_permutation_p,omitempty"`
	ExactPermSeparable bool                   `json:"exact_permutation_separable,omitempty"`
	HolmAdjustedPermP  *float64               `json:"holm_adjusted_permutation_p,omitempty"`
	OrderSignFlipped   bool                   `json:"order_sign_flipped"`
	ContaminatedRounds int                    `json:"contaminated_rounds,omitempty"`
	Verdict            string                 `json:"verdict"` // "b_higher" | "a_higher" | "no_resolved_difference" | "contaminated"
	Reason             string                 `json:"reason"`
}

type ABReport struct {
	Observations []ABRoundObservation `json:"observations,omitempty"`
	Schema       string               `json:"schema"`
	Plan         ABPlan               `json:"plan"`
	Comparisons  []ABDepthComparison  `json:"comparisons"`
}

// AnalyzeAB computes paired per-depth B-A differences, 95% t-intervals, and
// order-consistency checks. Any difference that flips sign between AB and BA
// orders, or whose interval covers zero, yields "no_resolved_difference".
func AnalyzeAB(plan ABPlan, observations []ABRoundObservation) (ABReport, error) {
	if plan.Live != nil {
		if err := validateLiveRounds(plan, observations); err != nil {
			return ABReport{}, err
		}
	}
	byDepth := map[int][]ABRoundObservation{}
	for _, obs := range observations {
		if math.IsNaN(obs.AValue) || math.IsInf(obs.AValue, 0) || math.IsNaN(obs.BValue) || math.IsInf(obs.BValue, 0) {
			return ABReport{}, errors.New("A/B observations must be finite numbers")
		}
		byDepth[obs.Depth] = append(byDepth[obs.Depth], obs)
	}
	rep := ABReport{Schema: ABReportSchema, Plan: plan}
	if plan.Live != nil {
		rep.Observations = append([]ABRoundObservation(nil), observations...)
	}
	for _, depth := range plan.Depths {
		rep.Comparisons = append(rep.Comparisons, analyzeABDepth(depth, byDepth[depth]))
	}
	applyABHolmAdjustment(rep.Comparisons)
	return rep, nil
}

func analyzeABDepth(depth int, obs []ABRoundObservation) ABDepthComparison {
	comp := ABDepthComparison{Depth: depth, Rounds: len(obs)}
	diffs, abDiffs, baDiffs := collectABDepthDiffs(obs, &comp)
	if comp.ContaminatedRounds > 0 {
		comp.Verdict = "contaminated"
		comp.Reason = fmt.Sprintf("%d round(s) ran while the other endpoint was not idle", comp.ContaminatedRounds)
		return comp
	}
	if len(diffs) < minABRounds || len(abDiffs) == 0 || len(baDiffs) == 0 {
		comp.Verdict = "no_resolved_difference"
		comp.Reason = "insufficient counterbalanced clean rounds"
		return comp
	}
	comp.MeanDiffBMinusA, comp.CILow, comp.CIHigh = pairedDiffT95(diffs)
	comp.ABMeanDiff, comp.BAMeanDiff = meanSlice(abDiffs), meanSlice(baDiffs)
	if xo, ok := stats.CrossoverAnalysis(abDiffs, baDiffs); ok {
		comp.Crossover = &xo
	}
	if hl, ok := stats.HodgesLehmann(diffs); ok {
		comp.HodgesLehmannDiff = &hl
	}
	permP, permSep := stats.ExactPairedPermutation(diffs)
	comp.ExactPermP = &permP
	comp.ExactPermSeparable = permSep
	assignABDepthVerdict(&comp)
	return comp
}

func applyABHolmAdjustment(comparisons []ABDepthComparison) {
	var idxs []int
	var rawP []float64
	for i, c := range comparisons {
		if c.ExactPermP != nil {
			idxs = append(idxs, i)
			rawP = append(rawP, *c.ExactPermP)
		}
	}
	if len(idxs) < 2 {
		return
	}
	adj := stats.HolmAdjust(rawP)
	for k, idx := range idxs {
		v := adj[k]
		comparisons[idx].HolmAdjustedPermP = &v
	}
}

func collectABDepthDiffs(obs []ABRoundObservation, comp *ABDepthComparison) (diffs, abDiffs, baDiffs []float64) {
	for _, r := range obs {
		if !r.OtherEndpointIdle {
			comp.ContaminatedRounds++
			continue
		}
		d := r.BValue - r.AValue
		diffs = append(diffs, d)
		switch r.Order {
		case "AB":
			abDiffs = append(abDiffs, d)
		case "BA":
			baDiffs = append(baDiffs, d)
		}
	}
	return diffs, abDiffs, baDiffs
}

func assignABDepthVerdict(comp *ABDepthComparison) {
	if (comp.ABMeanDiff > 0 && comp.BAMeanDiff < 0) || (comp.ABMeanDiff < 0 && comp.BAMeanDiff > 0) {
		comp.OrderSignFlipped = true
		comp.Verdict = "no_resolved_difference"
		comp.Reason = "difference flipped sign between AB and BA orders (order/thermal drift, not a resolved build difference)"
		return
	}
	if comp.CILow <= 0 && comp.CIHigh >= 0 {
		comp.Verdict = "no_resolved_difference"
		comp.Reason = "95% paired difference interval covers zero"
		return
	}
	if comp.MeanDiffBMinusA > 0 {
		comp.Verdict = "b_higher"
		comp.Reason = "B exceeded A consistently across both orders with 95% paired CI above zero"
		return
	}
	comp.Verdict = "a_higher"
	comp.Reason = "A exceeded B consistently across both orders with 95% paired CI below zero"
}

func meanSlice(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return math.Round((sum/float64(len(xs)))*1e6) / 1e6
}

func pairedDiffT95(diffs []float64) (mean, lo, hi float64) {
	n := len(diffs)
	if n == 0 {
		return 0, 0, 0
	}
	mean = meanSlice(diffs)
	if n < 2 {
		return mean, mean, mean
	}
	var ss float64
	for _, d := range diffs {
		delta := d - mean
		ss += delta * delta
	}
	sd := math.Sqrt(ss / float64(n-1))
	half := stats.TCrit975(float64(n-1)) * sd / math.Sqrt(float64(n))
	return mean, math.Round((mean-half)*1e6) / 1e6, math.Round((mean+half)*1e6) / 1e6
}

// CounterbalancedCandidateOrder reproduces the proposed v1 schedule. Keep
// this algorithm stable for replay. It does not describe collection order.
func CounterbalancedCandidateOrder(candidates []string, rounds int, seed uint64) []string {
	if len(candidates) == 0 || rounds <= 0 {
		return nil
	}
	rng := randv2.New(randv2.NewPCG(seed, 0xBF58476D1CE4E5B9))
	out := make([]string, 0, len(candidates)*rounds)
	for r := range rounds {
		perm := append([]string(nil), candidates...)
		if r%2 == 1 {
			// Reverse base order on odd rounds for counterbalancing, then shuffle cleanly when >2 candidates.
			for i, j := 0, len(perm)-1; i < j; i, j = i+1, j-1 {
				perm[i], perm[j] = perm[j], perm[i]
			}
		}
		if len(perm) > 2 {
			rng.Shuffle(len(perm), func(i, j int) { perm[i], perm[j] = perm[j], perm[i] })
		}
		out = append(out, perm...)
	}
	return out
}
