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

func runGuardedSchedule(t *testing.T, d stats.NeedDesign, maxRounds int, outcomeFn func(round int, e stats.ScheduledEntry) stats.TrialOutcome) (stats.SequentialSchedule, stats.SequentialCompletion) {
	t.Helper()
	var seed [32]byte
	seed[0] = 0x42
	seed[31] = 0x24
	sched, err := stats.SealSequentialSchedule(stats.SequentialScheduleInput{
		MaxRounds:     maxRounds,
		ProfileDigest: "sha256:profile-guard-test",
		PolicyDigest:  "sha256:policy-guard-test",
		Needs:         []stats.NeedDesign{d},
		SeedSource:    stats.SeedSourceCSPRNG,
		SelectorSeed:  seed,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctrl, err := stats.NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	for {
		entries, round, ok, err := ctrl.NextRound(d.Need)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		obs := make([]stats.SequentialObservation, len(entries))
		for i, e := range entries {
			obs[i] = stats.SequentialObservation{
				ScheduleIndex: e.ScheduleIndex,
				Round:         e.Round,
				Need:          e.Need,
				Family:        e.Family,
				TaskID:        e.TaskID,
				InstanceSeed:  e.InstanceSeed,
				Outcome:       outcomeFn(round, e),
			}
		}
		if _, err := ctrl.RecordRound(d.Need, round, obs); err != nil {
			t.Fatal(err)
		}
	}
	comp, err := ctrl.Complete()
	if err != nil {
		t.Fatal(err)
	}
	return sched, comp
}

func assertHealthyUnflagged(t *testing.T, d stats.NeedDesign) {
	t.Helper()
	hSched, hComp := runGuardedSchedule(t, d, 60, func(_ int, _ stats.ScheduledEntry) stats.TrialOutcome {
		return stats.OutcomePass
	})
	hGot := hComp.Needs[0]
	if hGot.Decision != stats.DecisionAboveGate || len(hGot.FlaggedFamilies) != 0 {
		t.Fatalf("healthy control got decision=%s flagged=%v, want ABOVE_GATE unflagged", hGot.Decision, hGot.FlaggedFamilies)
	}
	for _, fg := range hGot.FamilyGuards {
		if fg.Flagged || fg.FirstCrossingRound != 0 {
			t.Fatalf("healthy control family guard unexpectedly flagged: %+v", fg)
		}
	}
	if err := stats.VerifySequentialReplay(hSched, hComp); err != nil {
		t.Fatalf("VerifySequentialReplay healthy: %v", err)
	}
}

func TestSequentialControllerRejectsDeadFamilyPass(t *testing.T) {
	for _, tc := range []struct {
		need, gate, failing string
		wantRound           int
	}{
		{"tool_restraint", "7/10", "tool_result_injection", 7},
		{"tool_calling", "7/10", "tool_args_exact", 7},
		{"structured_output", "3/4", "tool_args", 6},
		{"instruction_precision", "7/10", "delimited_fields", 7},
	} {
		t.Run(tc.need, func(t *testing.T) {
			d := familyDesign(t, tc.need, tc.gate)
			sched, comp := runGuardedSchedule(t, d, 60, func(_ int, e stats.ScheduledEntry) stats.TrialOutcome {
				if e.Family == tc.failing {
					return stats.OutcomeFail
				}
				return stats.OutcomePass
			})
			got := comp.Needs[0]
			wantReason := stats.FamilyGuardStopReasonPrefix + tc.failing
			if got.Decision != stats.DecisionInconclusive || got.RoundsExecuted != tc.wantRound || got.FirstCrossingRound != tc.wantRound || got.StopReason != wantReason {
				t.Fatalf("dead family got decision=%s rounds=%d first=%d stop_reason=%q, want INCONCLUSIVE at round %d with %q",
					got.Decision, got.RoundsExecuted, got.FirstCrossingRound, got.StopReason, tc.wantRound, wantReason)
			}
			if len(got.FlaggedFamilies) != 1 || got.FlaggedFamilies[0] != tc.failing {
				t.Fatalf("flagged families = %v, want [%s]", got.FlaggedFamilies, tc.failing)
			}
			if len(got.FamilyGuards) != len(d.Families) || len(sched.FamilyGuards) != 1 {
				t.Fatalf("guard metadata counts: completion=%d schedule=%d", len(got.FamilyGuards), len(sched.FamilyGuards))
			}
			if err := stats.VerifySequentialReplay(sched, comp); err != nil {
				t.Fatalf("VerifySequentialReplay: %v", err)
			}
			assertHealthyUnflagged(t, d)
		})
	}
}

func TestFamilyGuardCustomFloorAndValidation(t *testing.T) {
	d := familyDesign(t, "tool_restraint", "7/10")
	d.FamilyGuardFloor = "1/2"
	sched, comp := runGuardedSchedule(t, d, 60, func(_ int, e stats.ScheduledEntry) stats.TrialOutcome {
		if e.Family == "tool_result_injection" {
			return stats.OutcomeFail
		}
		return stats.OutcomePass
	})
	if len(sched.FamilyGuards) != 1 || sched.FamilyGuards[0].Floor != "1/2" || sched.FamilyGuards[0].Threshold != "240" {
		t.Fatalf("sealed custom guard spec = %+v", sched.FamilyGuards)
	}
	got := comp.Needs[0]
	if got.Decision != stats.DecisionInconclusive || got.StopReason != "family_below_gate:tool_result_injection" || got.RoundsExecuted >= 30 {
		t.Fatalf("custom floor got decision=%s rounds=%d stop_reason=%q", got.Decision, got.RoundsExecuted, got.StopReason)
	}
	if err := stats.VerifySequentialReplay(sched, comp); err != nil {
		t.Fatalf("VerifySequentialReplay custom floor: %v", err)
	}

	for _, bad := range []stats.NeedDesign{
		{
			Need: "exceeds_gate", Gate: "7/10", FamilyGuardFloor: "4/5",
			Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t1"}}, {Family: "f2", TaskIDs: []string{"t2"}}},
		},
		{
			Need: "bad_rat", Gate: "7/10", FamilyGuardFloor: "0",
			Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t1"}}, {Family: "f2", TaskIDs: []string{"t2"}}},
		},
		{
			Need: "single_family_floor", Gate: "7/10", FamilyGuardFloor: "1/2",
			Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t1"}}},
		},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("expected invalid design %q to fail validation", bad.Need)
		}
	}
}

func TestFamilyGuardSameRoundAboveCollision(t *testing.T) {
	// Gate 1/2, K=2, threshold 80, big has 13 tasks and tiny has 1 task (Z=13/14).
	// On round 11 both pooled E_plus >= 40 and tiny's guard E_minus >= 80 cross;
	// the per-family guard must veto ABOVE_GATE and stop as INCONCLUSIVE.
	bigTasks := make([]string, 13)
	for i := range bigTasks {
		bigTasks[i] = "b" + string(rune('a'+i))
	}
	design := stats.NeedDesign{
		Need: "collision",
		Gate: "1/2",
		Families: []stats.FamilyDesign{
			{Family: "big", TaskIDs: bigTasks},
			{Family: "tiny", TaskIDs: []string{"t0"}},
		},
	}
	sched, comp := runGuardedSchedule(t, design, 20, func(_ int, e stats.ScheduledEntry) stats.TrialOutcome {
		if e.Family == "tiny" {
			return stats.OutcomeFail
		}
		return stats.OutcomePass
	})
	got := comp.Needs[0]
	ePlus, err := stats.ParseStrictRat(got.FinalEPlus)
	if err != nil {
		t.Fatal(err)
	}
	if ePlus.Cmp(stats.DefaultCrossingThreshold()) < 0 {
		t.Fatalf("test setup did not reach pooled E_plus >= 40 on guard round %d (e_plus=%s)", got.RoundsExecuted, got.FinalEPlus)
	}
	if got.Decision != stats.DecisionInconclusive || got.StopReason != "family_below_gate:tiny" || got.RoundsExecuted != 11 {
		t.Fatalf("same-round ABOVE_GATE + guard collision got decision=%s rounds=%d stop_reason=%q, want INCONCLUSIVE round 11 family_below_gate:tiny",
			got.Decision, got.RoundsExecuted, got.StopReason)
	}
	if err := stats.VerifySequentialReplay(sched, comp); err != nil {
		t.Fatalf("VerifySequentialReplay collision: %v", err)
	}
}

func TestFamilyGuardBelowPrecedence(t *testing.T) {
	// Gate 7/10, K=2, f1 (weight 2) always fails, f2 (weight 1) passes on round 1
	// and fails thereafter. On round 6 both pooled E_minus >= 40 and f1's guard
	// E_minus >= 80 cross simultaneously; BELOW_GATE takes precedence while the
	// guard snapshot records f1's crossing.
	belowDesign := stats.NeedDesign{
		Need: "below_tie",
		Gate: "7/10",
		Families: []stats.FamilyDesign{
			{Family: "f1", TaskIDs: []string{"a1", "a2"}},
			{Family: "f2", TaskIDs: []string{"b1"}},
		},
	}
	belowSched, belowComp := runGuardedSchedule(t, belowDesign, 20, func(round int, e stats.ScheduledEntry) stats.TrialOutcome {
		if e.Family == "f1" {
			return stats.OutcomeFail
		}
		if round == 1 {
			return stats.OutcomePass
		}
		return stats.OutcomeFail
	})
	bGot := belowComp.Needs[0]
	if bGot.Decision != stats.DecisionBelowGate || bGot.StopReason != "lower_crossing" || bGot.RoundsExecuted != 6 {
		t.Fatalf("BELOW_GATE precedence got decision=%s rounds=%d stop_reason=%q", bGot.Decision, bGot.RoundsExecuted, bGot.StopReason)
	}
	if !bGot.FamilyGuards[0].Flagged || bGot.FamilyGuards[0].FirstCrossingRound != 6 {
		t.Fatalf("expected simultaneous guard crossing on f1 at round 6, got %+v", bGot.FamilyGuards[0])
	}
	if err := stats.VerifySequentialReplay(belowSched, belowComp); err != nil {
		t.Fatalf("VerifySequentialReplay below tie: %v", err)
	}
}

func TestFamilyGuardMultiFlagAndUnscorable(t *testing.T) {
	multiDesign := stats.NeedDesign{
		Need: "multi_flag",
		Gate: "7/10",
		Families: []stats.FamilyDesign{
			{Family: "ok1", TaskIDs: []string{"o1", "o2", "o3"}},
			{Family: "ok2", TaskIDs: []string{"o4", "o5", "o6"}},
			{Family: "dead_a", TaskIDs: []string{"da"}},
			{Family: "dead_b", TaskIDs: []string{"db"}},
		},
	}
	mSched, mComp := runGuardedSchedule(t, multiDesign, 20, func(_ int, e stats.ScheduledEntry) stats.TrialOutcome {
		if e.Family == "dead_a" || e.Family == "dead_b" {
			return stats.OutcomeFail
		}
		return stats.OutcomePass
	})
	mGot := mComp.Needs[0]
	if mGot.Decision != stats.DecisionInconclusive || mGot.StopReason != "family_below_gate:dead_a,dead_b" {
		t.Fatalf("multi-family flag got decision=%s stop_reason=%q", mGot.Decision, mGot.StopReason)
	}
	if err := stats.VerifySequentialReplay(mSched, mComp); err != nil {
		t.Fatalf("VerifySequentialReplay multi flag: %v", err)
	}

	uDesign := stats.NeedDesign{
		Need: "unscorable_mid",
		Gate: "7/10",
		Families: []stats.FamilyDesign{
			{Family: "f1", TaskIDs: []string{"a1"}},
			{Family: "f2", TaskIDs: []string{"b1"}},
		},
	}
	uSched, uComp := runGuardedSchedule(t, uDesign, 10, func(round int, e stats.ScheduledEntry) stats.TrialOutcome {
		if round == 2 && e.Family == "f2" {
			return stats.OutcomeSkip
		}
		return stats.OutcomePass
	})
	uGot := uComp.Needs[0]
	if uGot.Decision != stats.DecisionUnscorable || uGot.RoundsExecuted != 2 {
		t.Fatalf("unscorable mid-run got decision=%s rounds=%d", uGot.Decision, uGot.RoundsExecuted)
	}
	if err := stats.VerifySequentialReplay(uSched, uComp); err != nil {
		t.Fatalf("VerifySequentialReplay unscorable: %v", err)
	}
}

func TestFamilyGuardErrorPaths(t *testing.T) {
	single := stats.NeedDesign{
		Need:     "single",
		Gate:     "7/10",
		Families: []stats.FamilyDesign{{Family: "only", TaskIDs: []string{"t1"}}},
	}
	if _, err := single.EffectiveFamilyGuardFloor(); err == nil {
		t.Fatal("expected single-family EffectiveFamilyGuardFloor error")
	}
	if _, err := stats.FamilyGuardThreshold(1); err == nil {
		t.Fatal("expected single-family threshold error")
	}
	if _, err := stats.NewFamilyGuardSet(single); err == nil {
		t.Fatal("expected single-family NewFamilyGuardSet error")
	}
	multi := stats.NeedDesign{
		Need: "multi",
		Gate: "7/10",
		Families: []stats.FamilyDesign{
			{Family: "f1", TaskIDs: []string{"a1"}},
			{Family: "f2", TaskIDs: []string{"b1"}},
		},
	}
	gs, err := stats.NewFamilyGuardSet(multi)
	if err != nil {
		t.Fatal(err)
	}
	if spec := gs.Spec(); spec.Floor != "7/10" || spec.Threshold != "80" || spec.Families != 2 {
		t.Fatalf("unexpected guard spec: %+v", spec)
	}
	if _, err := gs.Step(0, map[string]stats.TrialOutcome{"f1": stats.OutcomePass, "f2": stats.OutcomePass}); err == nil {
		t.Fatal("accepted non-positive guard round")
	}
	if _, err := gs.Step(1, map[string]stats.TrialOutcome{"f1": stats.OutcomePass}); err == nil {
		t.Fatal("accepted wrong outcome count")
	}
	if _, err := gs.Step(1, map[string]stats.TrialOutcome{"f1": stats.OutcomePass, "other": stats.OutcomePass}); err == nil {
		t.Fatal("accepted missing family outcome")
	}
	if _, err := gs.Step(1, map[string]stats.TrialOutcome{"f1": stats.OutcomePass, "f2": stats.OutcomeSkip}); err == nil {
		t.Fatal("accepted non-binary outcome in family guard")
	}
	proc, err := stats.NewSequentialNeedProcess(multi)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := proc.FinalizeAtCap(""); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Step(map[string]stats.TrialOutcome{"f1": stats.OutcomePass, "f2": stats.OutcomePass}); err == nil {
		t.Fatal("stepped stopped SequentialNeedProcess")
	}
	if _, err := proc.FinalizeAtCap(""); err == nil {
		t.Fatal("re-finalized stopped SequentialNeedProcess")
	}
}

type guardTamperCase struct {
	name   string
	mutate func(*stats.SequentialSchedule, *stats.SequentialCompletion)
}

func guardTamperVectors(extraRound stats.ScheduledRound) []guardTamperCase {
	return []guardTamperCase{
		{"schedule_missing_guards", func(s *stats.SequentialSchedule, _ *stats.SequentialCompletion) {
			s.FamilyGuards = nil
		}},
		{"schedule_tampered_floor", func(s *stats.SequentialSchedule, _ *stats.SequentialCompletion) {
			s.FamilyGuards[0].Floor = "1/2"
		}},
		{"schedule_tampered_threshold", func(s *stats.SequentialSchedule, _ *stats.SequentialCompletion) {
			s.FamilyGuards[0].Threshold = "999"
		}},
		{"completion_missing_guards", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			c.Needs[0].FamilyGuards = nil
		}},
		{"completion_altered_guard_wealth", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			c.Needs[0].FamilyGuards[0].FinalEMinus = "1"
		}},
		{"completion_cleared_guard_flag", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			for i := range c.Needs[0].FamilyGuards {
				c.Needs[0].FamilyGuards[i].Flagged = false
			}
		}},
		{"completion_altered_guard_crossing_round", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			for i := range c.Needs[0].FamilyGuards {
				if c.Needs[0].FamilyGuards[i].Flagged {
					c.Needs[0].FamilyGuards[i].FirstCrossingRound++
				}
			}
		}},
		{"completion_cleared_flagged_families", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			c.Needs[0].FlaggedFamilies = nil
		}},
		{"completion_wrong_stop_reason", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			c.Needs[0].StopReason = "max_rounds_reached"
		}},
		{"completion_claims_below_gate", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			c.Needs[0].Decision = stats.DecisionBelowGate
			c.Needs[0].StopReason = "lower_crossing"
		}},
		{"completion_post_guard_stop_observations", func(_ *stats.SequentialSchedule, c *stats.SequentialCompletion) {
			for _, e := range extraRound.Entries {
				c.Observations = append(c.Observations, stats.SequentialObservation{
					ScheduleIndex: e.ScheduleIndex, Round: e.Round, Need: e.Need,
					Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: stats.OutcomePass,
				})
			}
		}},
	}
}

func TestReplayRejectsTamperedFamilyGuardStates(t *testing.T) {
	d := familyDesign(t, "tool_restraint", "7/10")
	sched, comp := runGuardedSchedule(t, d, 50, func(_ int, e stats.ScheduledEntry) stats.TrialOutcome {
		if e.Family == "tool_result_injection" {
			return stats.OutcomeFail
		}
		return stats.OutcomePass
	})
	extraRound := sched.Rounds[comp.Needs[0].RoundsExecuted]
	for _, tc := range guardTamperVectors(extraRound) {
		t.Run(tc.name, func(t *testing.T) {
			sCopy := sched
			sCopy.FamilyGuards = append([]stats.FamilyGuardSpec(nil), sched.FamilyGuards...)
			cCopy := comp
			cCopy.Needs = append([]stats.NeedCompletion(nil), comp.Needs...)
			cCopy.Needs[0].FlaggedFamilies = append([]string(nil), comp.Needs[0].FlaggedFamilies...)
			cCopy.Needs[0].FamilyGuards = append([]stats.FamilyGuardResult(nil), comp.Needs[0].FamilyGuards...)
			cCopy.Observations = append([]stats.SequentialObservation(nil), comp.Observations...)
			tc.mutate(&sCopy, &cCopy)
			if err := stats.VerifySequentialReplay(sCopy, cCopy); err == nil {
				t.Fatalf("%s: VerifySequentialReplay accepted tampered guard state", tc.name)
			}
		})
	}
}
