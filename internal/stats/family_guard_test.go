package stats_test

import (
	"math/big"
	"testing"

	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/stats"
)

// Experiment for #247 only. A lower-side family crossing would withhold
// a pooled verdict. It cannot establish that the whole need is below gate.
func familyFlag(gate *big.Rat, families, rounds, passes int) bool {
	// A pass multiplies the lower bet by 1-c, a failure by 1+c*g/(1-g).
	// No upper boundary stops this one-sided process.
	one := big.NewRat(1, 1)
	odds := new(big.Rat).Quo(gate, new(big.Rat).Sub(one, gate))
	grid := stats.BetGrid()
	sum := new(big.Rat)
	for _, c := range grid {
		win := new(big.Rat).Sub(one, c)
		loss := new(big.Rat).Add(one, new(big.Rat).Mul(c, odds))
		sum.Add(sum, new(big.Rat).Mul(ratPower(win, passes), ratPower(loss, rounds-passes)))
	}
	threshold := new(big.Rat).Mul(stats.DefaultCrossingThreshold(), big.NewRat(int64(families*len(grid)), 1))
	return sum.Cmp(threshold) >= 0
}

func ratPower(x *big.Rat, n int) *big.Rat {
	exponent := big.NewInt(int64(n))
	return new(big.Rat).SetFrac(new(big.Int).Exp(x.Num(), exponent, nil), new(big.Int).Exp(x.Denom(), exponent, nil))
}

func familyDesign(t *testing.T, need, gate string) stats.NeedDesign {
	t.Helper()
	spec, err := eval.LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	d := stats.NeedDesign{Need: need, Gate: gate}
	byName := make(map[string]int)
	for _, check := range spec.Checks {
		if check.Need != need {
			continue
		}
		i, ok := byName[check.Family]
		if !ok {
			i = len(d.Families)
			byName[check.Family] = i
			d.Families = append(d.Families, stats.FamilyDesign{Family: check.Family})
		}
		d.Families[i].TaskIDs = append(d.Families[i].TaskIDs, check.ID)
	}
	if len(d.Families) != 6 {
		t.Fatalf("%s has %d families, revisit the six-family experiment", need, len(d.Families))
	}
	return d
}

// Run through the pooled crossing even when a guard would have stopped
// the experiment, so the paired control sees exactly the same outcomes.
func compareStops(t *testing.T, d stats.NeedDesign, failing string) (int, int) {
	t.Helper()
	gate, err := stats.ParseGateRat(d.Gate)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := stats.NewBettingProcess(gate)
	if err != nil {
		t.Fatal(err)
	}
	outcomes := make(map[string]stats.TrialOutcome)
	for _, f := range d.Families {
		outcomes[f.Family] = stats.OutcomePass
	}
	if failing != "" {
		outcomes[failing] = stats.OutcomeFail
	}
	z, missing, err := stats.RoundScore(d, outcomes)
	if err != nil || missing {
		t.Fatalf("invalid round, missing=%v err=%v", missing, err)
	}
	first := 0
	for round := 1; round <= 400; round++ {
		s, err := pool.Step(z)
		if err != nil {
			t.Fatal(err)
		}
		// All families except the designated failure have all passes.
		passes := round
		if failing != "" {
			passes = 0
		}
		if first == 0 && familyFlag(gate, len(d.Families), round, passes) {
			first = round
		}
		if s.Decision != stats.DecisionContinue {
			if s.Decision != stats.DecisionAboveGate {
				t.Fatalf("unexpected pooled decision %s", s.Decision)
			}
			return round, first
		}
	}
	t.Fatal("pooled process did not cross")
	return 0, 0
}

func TestFamilyGuardAgainstPooledCrossings(t *testing.T) {
	for _, tc := range []struct {
		need, gate, failing string
		pooled, guarded     int
	}{
		{"tool_restraint", "7/10", "tool_result_injection", 30, 7},
		{"tool_calling", "7/10", "tool_args_exact", 38, 7},
		{"structured_output", "3/4", "tool_args", 44, 6},
		{"instruction_precision", "7/10", "delimited_fields", 33, 7},
	} {
		t.Run(tc.need, func(t *testing.T) {
			d := familyDesign(t, tc.need, tc.gate)
			pooled, guarded := compareStops(t, d, tc.failing)
			if pooled != tc.pooled || guarded != tc.guarded {
				t.Fatalf("pooled round %d, family flag %d, want %d and %d", pooled, guarded, tc.pooled, tc.guarded)
			}
			healthy, flag := compareStops(t, d, "")
			if flag != 0 || healthy >= pooled {
				t.Fatalf("all-pass control stopped at %d with flag %d", healthy, flag)
			}
		})
	}
}

// Exact finite-horizon probability for independent Bernoulli rounds within
// one family. Absorb all paths on their first crossing. Keeping the common
// denominator p.Denom()^round lets the recurrence use only integers.
func firstFlagProbability(gate, p *big.Rat, families, horizon int) *big.Rat {
	live := make([]big.Int, horizon+1)
	live[0].SetInt64(1)
	fail := new(big.Int).Sub(p.Denom(), p.Num())
	minPasses := 0
	for round := 1; round <= horizon; round++ {
		for k := round; k >= minPasses; k-- {
			live[k].Mul(&live[k], fail)
			if k > minPasses {
				live[k].Add(&live[k], new(big.Int).Mul(&live[k-1], p.Num()))
			}
		}
		// At a fixed round, every lower bet decreases with pass count.
		// An additional failure can only increase it, so the cutoff never falls.
		for familyFlag(gate, families, round, minPasses) {
			live[minPasses].SetInt64(0)
			minPasses++
		}
	}
	survived := new(big.Int)
	for k := range live {
		survived.Add(survived, &live[k])
	}
	denom := new(big.Int).Exp(p.Denom(), big.NewInt(int64(horizon)), nil)
	return new(big.Rat).SetFrac(new(big.Int).Sub(denom, survived), denom)
}

// Compare against the engine through its own threshold of 40.
// Here the crossing for one family of all failures occurs on round five.
func TestFamilyGuardFirstHit(t *testing.T) {
	gate := big.NewRat(3, 4)
	p, err := stats.NewBettingProcess(gate)
	if err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 5; round++ {
		state, err := p.Step(big.NewRat(0, 1))
		if err != nil {
			t.Fatal(err)
		}
		if familyFlag(gate, 1, round, 0) != (state.Decision == stats.DecisionBelowGate) {
			t.Fatalf("round %d disagrees with engine at lower wealth %s", round, state.EMinus)
		}
	}
	// Exactly six consecutive failures can flag one of six families
	// by round six. Count that path only once, even after a later pass.
	for _, horizon := range []int{6, 7} {
		prob := firstFlagProbability(gate, gate, 6, horizon)
		if prob.Cmp(big.NewRat(1, 4096)) != 0 {
			t.Fatalf("first flag by %d has probability %s", horizon, prob)
		}
	}
}

func TestFamilyGuardFalseFlags(t *testing.T) {
	const families = 6
	for _, tc := range []struct {
		gate, p *big.Rat
		rounded string
	}{
		{big.NewRat(7, 10), big.NewRat(7, 10), "0.01451698"},
		{big.NewRat(7, 10), big.NewRat(3, 4), "0.00121196"},
		{big.NewRat(3, 4), big.NewRat(3, 4), "0.01622347"},
		{big.NewRat(3, 4), big.NewRat(4, 5), "0.00145692"},
	} {
		anyFlag := firstFlagProbability(tc.gate, tc.p, families, 400)
		anyFlag.Mul(anyFlag, big.NewRat(families, 1))
		if anyFlag.Cmp(big.NewRat(1, 40)) > 0 || anyFlag.FloatString(8) != tc.rounded {
			t.Fatalf("gate %s, p %s, union bound %s, want %s", tc.gate, tc.p, anyFlag.FloatString(8), tc.rounded)
		}
	}
}
