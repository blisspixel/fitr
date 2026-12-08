package score

import (
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/stats"
)

// ScoreLegacyV9 reconstructs policy v9 scorecards. That policy estimated
// intra-cluster correlation rho from the run's own outcomes (ANOVA ICC),
// which made a perfect run fall back to rho = 1 while a single miss dropped
// rho near 0. Policy v10 fixes rho = 1 before the run so need intervals are
// monotone in passes; sealed v9 cards still replay under v9 here.
func ScoreLegacyV9(m Measured, p device.Profile) Scorecard {
	return score(m, p, scoreSemantics{
		requireTTFTResidency:       true,
		recordCapabilities:         true,
		exactNeedClaims:            true,
		distinguishIsolationSkip:   true,
		nameIsolationSkip:          true,
		extractionMissInconclusive: true,
	})
}

// IntervalLegacyANOVA returns the pre-v10 ANOVA-ICC clustered Wilson interval
// for replaying sealed scorecards and decisions under policies v3 through v9.
func (p Pool) IntervalLegacyANOVA() stats.Interval {
	return stats.ClusteredWilson(p.clusters())
}

func poolInterval(pool Pool, fixedRhoOne bool) stats.Interval {
	if fixedRhoOne {
		return stats.ClusteredWilsonFixedRho(pool.clusters(), 1.0)
	}
	return stats.ClusteredWilson(pool.clusters())
}
