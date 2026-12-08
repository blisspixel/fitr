package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	maxDeclaredEngineFlags   = 16
	maxDeclaredEngineFlagLen = 128
)

// ServingDigestAgreement reports whether repeated identical greedy requests
// produced identical SHA-256 output digests under concurrent load and under
// an optional sequential control phase. No generated text is stored.
// Divergence is its own disposition -- never a quality failure and never a
// Board verdict.
type ServingDigestAgreement struct {
	Disposition                          string   `json:"disposition"`
	SequentialControlN                   int      `json:"sequential_control_n"`
	SequentialDistinctDigests            int      `json:"sequential_distinct_digests"`
	SequentialZeroDivergenceUpperBound95 *float64 `json:"sequential_zero_divergence_upper_bound_95,omitempty"`
	ConcurrentN                          int      `json:"concurrent_n"`
	ConcurrentDistinctDigests            int      `json:"concurrent_distinct_digests"`
	ConcurrentZeroDivergenceUpperBound95 *float64 `json:"concurrent_zero_divergence_upper_bound_95,omitempty"`
	CacheState                           string   `json:"cache_state"`
	DeclaredEngineFlags                  []string `json:"declared_engine_flags,omitempty"`
	Summary                              string   `json:"summary"`
}

// OutputDigest returns the canonical lowercase sha256:<hex> digest of generated
// text without retaining any raw text.
func OutputDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ZeroDivergenceUpperBound95 returns the exact 95% Clopper-Pearson upper bound
// on true divergence probability when 0 of n trials diverged: 1 - 0.05^(1/n).
func ZeroDivergenceUpperBound95(n int) (float64, bool) {
	if n <= 0 {
		return 0, false
	}
	return 1 - math.Pow(0.05, 1.0/float64(n)), true
}

// SealServingPlanOptions attaches optional sequential control count and
// operator-declared engine flags (recorded as declared, never as observed) to
// a serving plan and recomputes PlanSHA256.
func SealServingPlanOptions(plan ServingPlan, controlRequests int, declaredFlags []string) (ServingPlan, error) {
	plan.SequentialControlRequests = controlRequests
	if len(declaredFlags) > 0 {
		cleaned := make([]string, 0, len(declaredFlags))
		for _, f := range declaredFlags {
			f = strings.TrimSpace(f)
			if f != "" {
				cleaned = append(cleaned, f)
			}
		}
		sort.Strings(cleaned)
		plan.DeclaredEngineFlags = cleaned
	}
	if err := plan.validateWithoutDigest(); err != nil {
		return ServingPlan{}, err
	}
	digest, err := servingPlanDigest(plan)
	if err != nil {
		return ServingPlan{}, err
	}
	plan.PlanSHA256 = digest
	return plan, nil
}

func summarizeDigestAgreement(plan ServingPlan, control, evaluated []ServingRequestObservation) *ServingDigestAgreement {
	seqN, seqDistinct := countDistinctDigests(control)
	concN, concDistinct := countDistinctDigests(evaluated)
	if seqN == 0 && concN == 0 && len(plan.DeclaredEngineFlags) == 0 && plan.SequentialControlRequests == 0 {
		return nil
	}
	out := &ServingDigestAgreement{
		SequentialControlN:        seqN,
		SequentialDistinctDigests: seqDistinct,
		ConcurrentN:               concN,
		ConcurrentDistinctDigests: concDistinct,
		CacheState:                summarizeServingCacheState(control, evaluated),
		DeclaredEngineFlags:       append([]string(nil), plan.DeclaredEngineFlags...),
	}
	if seqN > 0 && seqDistinct == 1 {
		if b, ok := ZeroDivergenceUpperBound95(seqN); ok {
			r := roundServing(b, 4)
			out.SequentialZeroDivergenceUpperBound95 = &r
		}
	}
	if concN > 0 && concDistinct == 1 {
		if b, ok := ZeroDivergenceUpperBound95(concN); ok {
			r := roundServing(b, 4)
			out.ConcurrentZeroDivergenceUpperBound95 = &r
		}
	}
	out.Disposition, out.Summary = classifyDigestAgreement(out)
	return out
}

func countDistinctDigests(reqs []ServingRequestObservation) (int, int) {
	seen := map[string]struct{}{}
	count := 0
	for _, req := range reqs {
		d := strings.TrimSpace(req.OutputSHA256)
		if d == "" {
			continue
		}
		count++
		seen[d] = struct{}{}
	}
	return count, len(seen)
}

func summarizeServingCacheState(control, evaluated []ServingRequestObservation) string {
	var hits, zeros int
	for _, group := range [][]ServingRequestObservation{control, evaluated} {
		for _, req := range group {
			if req.CachedTokens == nil {
				continue
			}
			if *req.CachedTokens > 0 {
				hits++
			} else {
				zeros++
			}
		}
	}
	switch {
	case hits == 0 && zeros == 0:
		return "unknown"
	case hits > 0 && zeros > 0:
		return "mixed"
	case hits > 0:
		return "observed_hits"
	default:
		return "observed_zero"
	}
}

func classifyDigestAgreement(a *ServingDigestAgreement) (string, string) {
	flagNote := ""
	if len(a.DeclaredEngineFlags) > 0 {
		flagNote = "; engine flags are operator-declared, not runtime-observed"
	}
	switch {
	case a.SequentialControlN == 0 && a.ConcurrentN == 0:
		return "unobserved", "no output digests recorded" + flagNote
	case a.SequentialDistinctDigests > 1:
		return "runtime_nondeterminism", fmt.Sprintf(
			"sequential control diverged (%d distinct digests across n=%d; concurrent %d distinct across n=%d): runtime nondeterminism, separate from quality%s",
			a.SequentialDistinctDigests, a.SequentialControlN, a.ConcurrentDistinctDigests, a.ConcurrentN, flagNote)
	case a.ConcurrentDistinctDigests > 1:
		return "concurrent_divergence", fmt.Sprintf(
			"concurrent outputs diverged (%d distinct digests across n=%d; sequential control %d distinct across n=%d): load-side divergence disposition, not a quality failure%s",
			a.ConcurrentDistinctDigests, a.ConcurrentN, a.SequentialDistinctDigests, a.SequentialControlN, flagNote)
	default:
		boundPart := formatAgreementBound(a.ConcurrentN, a.ConcurrentZeroDivergenceUpperBound95)
		seqPart := "no sequential control"
		if a.SequentialControlN > 0 {
			seqPart = fmt.Sprintf("sequential control agreed (%s)", formatAgreementBound(a.SequentialControlN, a.SequentialZeroDivergenceUpperBound95))
		}
		return "agreed", fmt.Sprintf(
			"all observed output digests matched (%s; %s); agreement at finite n does not prove repeatability%s",
			boundPart, seqPart, flagNote)
	}
}

func formatAgreementBound(n int, bound *float64) string {
	if bound == nil {
		return fmt.Sprintf("n=%d", n)
	}
	wide := ""
	if *bound >= 0.25 {
		wide = " -- wide bound at low n"
	}
	return fmt.Sprintf("n=%d, 95%% zero-divergence upper bound <= %.2f%s", n, *bound, wide)
}
