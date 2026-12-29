package stats

import (
	"encoding/json"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"
)

func testTwoNeedDesign() []NeedDesign {
	return []NeedDesign{
		{
			Need: "coding",
			Gate: "4/5",
			Families: []FamilyDesign{
				{Family: "fam_a", TaskIDs: []string{"t1", "t2"}},
				{Family: "fam_b", TaskIDs: []string{"t3"}},
			},
		},
		{
			Need: "tool_restraint",
			Gate: "3/4",
			Families: []FamilyDesign{
				{Family: "tool_irrelevance", TaskIDs: []string{"ti1", "ti2"}},
			},
		},
	}
}

func testSingleNeedDesign(gate string) []NeedDesign {
	return []NeedDesign{{
		Need: "reasoning",
		Gate: gate,
		Families: []FamilyDesign{
			{Family: "f1", TaskIDs: []string{"a1", "a2"}},
			{Family: "f2", TaskIDs: []string{"b1"}},
		},
	}}
}

func testSelectorSeed(b byte) [32]byte {
	var seed [32]byte
	seed[0] = b
	seed[31] = b ^ 0xa5
	return seed
}

func testSealSchedule(t *testing.T, maxRounds int, needs []NeedDesign, seed [32]byte) SequentialSchedule {
	t.Helper()
	sched, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     maxRounds,
		ProfileDigest: "sha256:profile-v1",
		PolicyDigest:  "sha256:policy-v1",
		Needs:         needs,
		SeedSource:    SeedSourceCSPRNG,
		SelectorSeed:  seed,
	})
	if err != nil {
		t.Fatalf("SealSequentialSchedule: %v", err)
	}
	return sched
}

func makeRoundObservations(entries []ScheduledEntry, outcomeFn func(ScheduledEntry) TrialOutcome) []SequentialObservation {
	out := make([]SequentialObservation, len(entries))
	for i, e := range entries {
		out[i] = SequentialObservation{
			ScheduleIndex: e.ScheduleIndex,
			Round:         e.Round,
			Need:          e.Need,
			Family:        e.Family,
			TaskID:        e.TaskID,
			InstanceSeed:  e.InstanceSeed,
			Outcome:       outcomeFn(e),
		}
	}
	return out
}

func TestEProcessGoldenVectors(t *testing.T) {
	gate80, err := ParseGateRat("4/5")
	if err != nil {
		t.Fatal(err)
	}
	bp80, err := NewBettingProcess(gate80)
	if err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		score, wantPlus, wantMinus string
		wantDecision               SequentialDecision
	}{
		{"1", "347/320", "53/80", DecisionContinue},
		{"1", "4833/4096", "129/256", DecisionContinue},
		{"0", "244423/327680", "4477/5120", DecisionContinue},
	}
	for i, tc := range steps {
		z, err := ParseStrictRat(tc.score)
		if err != nil {
			t.Fatal(err)
		}
		snap, err := bp80.Step(z)
		if err != nil {
			t.Fatalf("step %d: %v", i+1, err)
		}
		if snap.EPlus != tc.wantPlus || snap.EMinus != tc.wantMinus || snap.Decision != tc.wantDecision {
			t.Fatalf("step %d got (%s, %s, %s), want (%s, %s, %s)",
				i+1, snap.EPlus, snap.EMinus, snap.Decision, tc.wantPlus, tc.wantMinus, tc.wantDecision)
		}
	}
}

func TestEProcessSecondGoldenVectorAndWeightedRoundScore(t *testing.T) {
	design := NeedDesign{
		Need: "weighted",
		Gate: "3/4",
		Families: []FamilyDesign{
			{Family: "heavy", TaskIDs: []string{"h1", "h2"}},
			{Family: "light", TaskIDs: []string{"l1"}},
		},
	}
	score, unscorable, err := RoundScore(design, map[string]TrialOutcome{
		"heavy": OutcomePass,
		"light": OutcomeFail,
	})
	if err != nil || unscorable || FormatRat(score) != "2/3" {
		t.Fatalf("RoundScore got (%v, %v, %v), want 2/3", FormatRat(score), unscorable, err)
	}
	gate, err := ParseGateRat(design.Gate)
	if err != nil {
		t.Fatal(err)
	}
	bp, err := NewBettingProcess(gate)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := bp.Step(score)
	if err != nil {
		t.Fatal(err)
	}
	if snap.EPlus != "77/80" || snap.EMinus != "89/80" {
		t.Fatalf("got (%s, %s), want (77/80, 89/80)", snap.EPlus, snap.EMinus)
	}
}

func TestExactSupermartingaleMeanAtBoundary(t *testing.T) {
	gate := big.NewRat(3, 5)
	oneMinusGate := big.NewRat(2, 5)
	const depth = 4
	totalWeightPlus := new(big.Rat)
	totalWeightMinus := new(big.Rat)
	for mask := range 1 << depth {
		bp, err := NewBettingProcess(gate)
		if err != nil {
			t.Fatal(err)
		}
		prob := big.NewRat(1, 1)
		for round := range depth {
			z := big.NewRat(0, 1)
			if mask&(1<<round) != 0 {
				z = big.NewRat(1, 1)
				prob.Mul(prob, gate)
			} else {
				prob.Mul(prob, oneMinusGate)
			}
			if _, err := bp.Step(z); err != nil {
				t.Fatal(err)
			}
		}
		snap := bp.Snapshot()
		ep, _ := ParseStrictRat(snap.EPlus)
		em, _ := ParseStrictRat(snap.EMinus)
		totalWeightPlus.Add(totalWeightPlus, new(big.Rat).Mul(prob, ep))
		totalWeightMinus.Add(totalWeightMinus, new(big.Rat).Mul(prob, em))
	}
	if totalWeightPlus.Cmp(big.NewRat(1, 1)) != 0 || totalWeightMinus.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("exact expectations (%s, %s) != (1, 1)", FormatRat(totalWeightPlus), FormatRat(totalWeightMinus))
	}
}

func TestStrictRatAndDesignValidation(t *testing.T) {
	for _, bad := range []string{"", " 1/2", "1/2 ", "1_0/2", "+1/2", "1/0", "NaN"} {
		if _, err := ParseStrictRat(bad); err == nil {
			t.Fatalf("ParseStrictRat(%q) succeeded", bad)
		}
	}
	for _, badGate := range []string{"0", "1", "-1/2", "5/4"} {
		if _, err := ParseGateRat(badGate); err == nil {
			t.Fatalf("ParseGateRat(%q) succeeded", badGate)
		}
	}
	if _, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     3,
		ProfileDigest: "p",
		PolicyDigest:  "q",
		Needs:         testSingleNeedDesign("4/5"),
		SeedSource:    SeedSourceUser,
		SelectorSeed:  testSelectorSeed(1),
	}); err == nil {
		t.Fatal("accepted ineligible user-picked seed")
	}
	if _, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     3,
		ProfileDigest: "p",
		PolicyDigest:  "q",
		Needs:         testSingleNeedDesign("4/5"),
		SelectorSeed:  testSelectorSeed(1),
	}); err == nil {
		t.Fatal("accepted explicit seed without csprng seed_source")
	}
}

func TestFiltrationBarrierAndReplayRoundTrip(t *testing.T) {
	sched := testSealSchedule(t, 4, testTwoNeedDesign(), testSelectorSeed(7))
	ctrl, err := NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	entries, round, ok, err := ctrl.NextRound("coding")
	if err != nil || !ok || round != 1 || len(entries) != 2 {
		t.Fatalf("NextRound got (round=%d ok=%v len=%d err=%v)", round, ok, len(entries), err)
	}
	if _, _, _, err := ctrl.NextRound("coding"); err == nil {
		t.Fatal("NextRound allowed peeking round 2 while round 1 pending")
	}
	obs := makeRoundObservations(entries, func(e ScheduledEntry) TrialOutcome {
		return OutcomePass
	})
	snap, err := ctrl.RecordRound("coding", 1, obs)
	if err != nil || snap.Decision != DecisionContinue {
		t.Fatalf("RecordRound got (%+v, %v)", snap, err)
	}
	reEntries, _, ok, err := ctrl.NextRound("tool_restraint")
	if err != nil || !ok {
		t.Fatalf("NextRound restraint err=%v ok=%v", err, ok)
	}
	reObs := makeRoundObservations(reEntries, func(e ScheduledEntry) TrialOutcome {
		return OutcomeSkip
	})
	reSnap, err := ctrl.RecordRound("tool_restraint", 1, reObs)
	if err != nil || reSnap.Decision != DecisionUnscorable || reSnap.EPlus != "1" {
		t.Fatalf("RecordRound restraint got (%+v, %v)", reSnap, err)
	}
	if _, _, ok, err := ctrl.NextRound("tool_restraint"); err != nil || ok {
		t.Fatalf("stopped unscorable need still yielded round: ok=%v err=%v", ok, err)
	}
	comp, err := ctrl.Complete()
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if err := VerifySequentialReplay(sched, comp); err != nil {
		t.Fatalf("VerifySequentialReplay: %v", err)
	}
	if comp.Needs[0].Scope != ScopeCrossFamily || comp.Needs[1].Scope != ScopeWithinFamily {
		t.Fatalf("scopes = (%s, %s), want (cross_family, within_family)", comp.Needs[0].Scope, comp.Needs[1].Scope)
	}
}

func runCompleteCSPRNGCrossing(t *testing.T, gate string, maxRounds int, outcomeFn func(int, ScheduledEntry) TrialOutcome) (SequentialSchedule, SequentialCompletion) {
	t.Helper()
	sched, err := SealSequentialSchedule(SequentialScheduleInput{
		MaxRounds:     maxRounds,
		ProfileDigest: "sha256:prof",
		PolicyDigest:  "sha256:pol",
		Needs:         testSingleNeedDesign(gate),
		SeedSource:    SeedSourceCSPRNG,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctrl, err := NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	for {
		entries, r, ok, err := ctrl.NextRound("reasoning")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		obs := makeRoundObservations(entries, func(e ScheduledEntry) TrialOutcome {
			return outcomeFn(r, e)
		})
		if _, err := ctrl.RecordRound("reasoning", r, obs); err != nil {
			t.Fatal(err)
		}
	}
	comp, err := ctrl.Complete()
	if err != nil {
		t.Fatal(err)
	}
	return sched, comp
}

func TestReplayCrossingAndStrictJSONRoundTrip(t *testing.T) {
	sched, comp := runCompleteCSPRNGCrossing(t, "4/5", 40, func(int, ScheduledEntry) TrialOutcome {
		return OutcomePass
	})
	got := comp.Needs[0]
	if got.Decision != DecisionAboveGate || got.FirstCrossingRound <= 0 || got.RoundsExecuted != got.FirstCrossingRound {
		t.Fatalf("unexpected upper crossing summary: %+v", got)
	}
	schedRaw, err := json.Marshal(sched)
	if err != nil {
		t.Fatal(err)
	}
	compRaw, err := json.Marshal(comp)
	if err != nil {
		t.Fatal(err)
	}
	decSched, err := DecodeSequentialScheduleJSON(schedRaw)
	if err != nil {
		t.Fatalf("DecodeSequentialScheduleJSON: %v", err)
	}
	decComp, err := DecodeSequentialCompletionJSON(compRaw)
	if err != nil {
		t.Fatalf("DecodeSequentialCompletionJSON: %v", err)
	}
	if err := VerifySequentialReplay(decSched, decComp); err != nil {
		t.Fatalf("VerifySequentialReplay after JSON round-trip: %v", err)
	}
	dupJSON := strings.Replace(string(compRaw), `"schema":"fitr.stats.sequential.completion.v1"`, `"schema":"fitr.stats.sequential.completion.v1","schema":"x"`, 1)
	if _, err := DecodeSequentialCompletionJSON([]byte(dupJSON)); err == nil {
		t.Fatal("strict JSON accepted duplicate key")
	}
	if _, err := DecodeSequentialCompletionJSON(append(compRaw, `{"extra":1}`...)); err == nil {
		t.Fatal("strict JSON accepted trailing data")
	}
}

func cloneCompletion(t *testing.T, comp SequentialCompletion) SequentialCompletion {
	t.Helper()
	raw, err := json.Marshal(comp)
	if err != nil {
		t.Fatal(err)
	}
	var out SequentialCompletion
	if err := strictjsonUnmarshalTest(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func strictjsonUnmarshalTest(raw []byte, into *SequentialCompletion) error {
	dec, err := DecodeSequentialCompletionJSON(raw)
	if err != nil {
		return err
	}
	*into = dec
	return nil
}

func TestReplayRejectsEveryTamperingVector(t *testing.T) {
	sched, comp := runCompleteCSPRNGCrossing(t, "4/5", 40, func(int, ScheduledEntry) TrialOutcome {
		return OutcomeFail
	})
	if comp.Needs[0].Decision != DecisionBelowGate || comp.Needs[0].FirstCrossingRound >= 10 {
		t.Fatalf("unexpected lower crossing: %+v", comp.Needs[0])
	}
	extra := sched.Rounds[comp.Needs[0].RoundsExecuted].Entries[0]
	vectors := []struct {
		name   string
		mutate func(*SequentialSchedule, *SequentialCompletion)
	}{
		{"commitment_mismatch", func(_ *SequentialSchedule, c *SequentialCompletion) { c.ScheduleCommitmentSHA256 = "bad" }},
		{"duplicate_observation", func(_ *SequentialSchedule, c *SequentialCompletion) {
			c.Observations = append(c.Observations, c.Observations[0])
		}},
		{"gap_in_rounds", func(_ *SequentialSchedule, c *SequentialCompletion) { c.Observations = c.Observations[2:] }},
		{"reorder_observations", func(_ *SequentialSchedule, c *SequentialCompletion) {
			c.Observations[0], c.Observations[2] = c.Observations[2], c.Observations[0]
		}},
		{"substitute_task", func(_ *SequentialSchedule, c *SequentialCompletion) { c.Observations[0].TaskID = "easy-fake" }},
		{"post_stop_observation", func(_ *SequentialSchedule, c *SequentialCompletion) {
			c.Observations = append(c.Observations, SequentialObservation{
				ScheduleIndex: extra.ScheduleIndex, Round: extra.Round, Need: extra.Need,
				Family: extra.Family, TaskID: extra.TaskID, InstanceSeed: extra.InstanceSeed, Outcome: OutcomePass,
			})
		}},
		{"wrong_first_crossing", func(_ *SequentialSchedule, c *SequentialCompletion) { c.Needs[0].FirstCrossingRound++ }},
		{"wrong_decision", func(_ *SequentialSchedule, c *SequentialCompletion) { c.Needs[0].Decision = DecisionInconclusive }},
		{"tampered_schedule_task", func(s *SequentialSchedule, _ *SequentialCompletion) { s.Rounds[0].Entries[0].TaskID = "tampered" }},
	}
	for _, tc := range vectors {
		sCopy := sched
		sCopy.Rounds = append([]ScheduledRound(nil), sched.Rounds...)
		sCopy.Rounds[0].Entries = append([]ScheduledEntry(nil), sched.Rounds[0].Entries...)
		cCopy := cloneCompletion(t, comp)
		tc.mutate(&sCopy, &cCopy)
		if err := VerifySequentialReplay(sCopy, cCopy); err == nil {
			t.Fatalf("%s: VerifySequentialReplay accepted tampered data", tc.name)
		}
	}
}

func simulateGatePower(t *testing.T, gateRat *big.Rat, trueP float64, trials, maxRounds int, seed byte) (upper, lower int) {
	t.Helper()
	rng := rand.New(rand.NewChaCha8(testSelectorSeed(seed)))
	for range trials {
		bp, err := NewBettingProcess(gateRat)
		if err != nil {
			t.Fatal(err)
		}
		for range maxRounds {
			z := big.NewRat(0, 1)
			if rng.Float64() < trueP {
				z = big.NewRat(1, 1)
			}
			snap, err := bp.Step(z)
			if err != nil {
				t.Fatal(err)
			}
			if snap.Decision == DecisionAboveGate {
				upper++
				break
			}
			if snap.Decision == DecisionBelowGate {
				lower++
				break
			}
			if snap.Decision == DecisionProtocolConflict {
				t.Fatalf("unexpected double crossing")
			}
		}
	}
	return upper, lower
}

func TestEProcessCalibrationTypeIAndPower(t *testing.T) {
	gate, err := ParseGateRat("4/5")
	if err != nil {
		t.Fatal(err)
	}
	const trials = 1200
	upperNull, lowerNull := simulateGatePower(t, gate, 0.80, trials, 40, 11)
	if upperNull > 30 || lowerNull > 30 || upperNull+lowerNull > 60 {
		t.Fatalf("null false crossings upper=%d lower=%d exceeded alpha=0.05 on %d trials", upperNull, lowerNull, trials)
	}
	upperHigh, lowerHigh := simulateGatePower(t, gate, 0.99, 200, 45, 22)
	if upperHigh < 180 || lowerHigh > 0 {
		t.Fatalf("high rate power upper=%d lower=%d out of 200", upperHigh, lowerHigh)
	}
	upperLow, lowerLow := simulateGatePower(t, gate, 0.35, 200, 30, 33)
	if lowerLow < 195 || upperLow > 0 {
		t.Fatalf("low rate power upper=%d lower=%d out of 200", upperLow, lowerLow)
	}
}

func TestEProcessEdgeBranchesAndErrors(t *testing.T) {
	if _, err := NewBettingProcess(nil); err == nil {
		t.Fatal("accepted nil gate")
	}
	gate, _ := ParseGateRat("1/2")
	bp, _ := NewBettingProcess(gate)
	if _, err := bp.Step(big.NewRat(3, 2)); err == nil {
		t.Fatal("accepted z > 1")
	}
	snap, err := bp.MarkUnscorable()
	if err != nil || snap.Decision != DecisionUnscorable {
		t.Fatalf("MarkUnscorable got (%+v, %v)", snap, err)
	}
	if _, err := bp.Step(big.NewRat(1, 1)); err == nil {
		t.Fatal("stepped stopped process")
	}
	if _, err := bp.MarkUnscorable(); err == nil {
		t.Fatal("marked stopped process unscorable")
	}
	if _, err := bp.FinalizeAtCap(""); err == nil {
		t.Fatal("finalized stopped process")
	}
	bp2, _ := NewBettingProcess(gate)
	bp2.applyCrossing(big.NewRat(40, 1), big.NewRat(40, 1))
	if bp2.decision != DecisionProtocolConflict || bp2.stopReason != "double_crossing" {
		t.Fatalf("double crossing got (%s, %s)", bp2.decision, bp2.stopReason)
	}
}

func TestDesignRoundScoreAndControllerErrorPaths(t *testing.T) {
	badDesigns := []NeedDesign{
		{Need: "", Gate: "1/2", Families: []FamilyDesign{{Family: "f", TaskIDs: []string{"t"}}}},
		{Need: "n", Gate: "1/2", Families: nil},
		{Need: "n", Gate: "1/2", Families: []FamilyDesign{{Family: "f"}, {Family: "f", TaskIDs: []string{"t"}}}},
		{Need: "n", Gate: "1/2", Families: []FamilyDesign{{Family: "f", TaskIDs: []string{"t", "t"}}}},
	}
	for i, d := range badDesigns {
		if err := d.Validate(); err == nil {
			t.Fatalf("bad design %d validated", i)
		}
	}
	d := testSingleNeedDesign("4/5")[0]
	if _, _, err := RoundScore(d, map[string]TrialOutcome{"f1": OutcomePass}); err == nil {
		t.Fatal("accepted incomplete outcomes map")
	}
	if _, _, err := RoundScore(d, map[string]TrialOutcome{"f1": OutcomePass, "f2": "BOGUS"}); err == nil {
		t.Fatal("accepted bogus outcome")
	}
	sched := testSealSchedule(t, 2, []NeedDesign{d}, testSelectorSeed(5))
	ctrl, err := NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ctrl.NextRound("missing"); err == nil {
		t.Fatal("accepted unknown need in NextRound")
	}
	if _, err := ctrl.RecordRound("reasoning", 1, nil); err == nil {
		t.Fatal("recorded unrevealed round")
	}
	comp, err := ctrl.Complete()
	if err != nil || comp.Needs[0].Decision != DecisionInconclusive || comp.Needs[0].StopReason != "terminated_before_cap" {
		t.Fatalf("early Complete got (%+v, %v)", comp, err)
	}
	if err := VerifySequentialReplay(sched, comp); err != nil {
		t.Fatalf("VerifySequentialReplay on 0-round completion: %v", err)
	}
}

func runOptionalStoppingNullTrial(t *testing.T, gate *big.Rat, rng *rand.Rand, maxRounds int) (naiveHit, upperHit, lowerHit bool) {
	t.Helper()
	bp, err := NewBettingProcess(gate)
	if err != nil {
		t.Fatal(err)
	}
	passes := 0
	for round := 1; round <= maxRounds; round++ {
		z := big.NewRat(0, 1)
		if rng.Float64() < 0.75 {
			z = big.NewRat(1, 1)
			passes++
		}
		if !naiveHit && round >= 6 && passes*10 >= round*9 {
			naiveHit = true
		}
		if upperHit || lowerHit {
			continue
		}
		snap, err := bp.Step(z)
		if err != nil {
			t.Fatal(err)
		}
		switch snap.Decision {
		case DecisionAboveGate:
			upperHit = true
		case DecisionBelowGate:
			lowerHit = true
		case DecisionProtocolConflict:
			t.Fatal("unexpected double crossing under null")
		}
	}
	return naiveHit, upperHit, lowerHit
}

func TestEProcessPlantedNegativeControlOptionalStoppingTypeI(t *testing.T) {
	gate, err := ParseGateRat("3/4")
	if err != nil {
		t.Fatal(err)
	}
	const (
		trials    = 1000
		maxRounds = 40
	)
	rng := rand.New(rand.NewChaCha8(testSelectorSeed(77)))
	naiveFalsePos, eUpperFalsePos, eLowerFalsePos := 0, 0, 0
	for range trials {
		naiveHit, upperHit, lowerHit := runOptionalStoppingNullTrial(t, gate, rng, maxRounds)
		if naiveHit {
			naiveFalsePos++
		}
		if upperHit {
			eUpperFalsePos++
		}
		if lowerHit {
			eLowerFalsePos++
		}
	}
	if naiveFalsePos <= 100 {
		t.Fatalf("planted naive peeker false positives = %d/%d, expected >10%% inflation under optional stopping", naiveFalsePos, trials)
	}
	if eUpperFalsePos > 30 || eLowerFalsePos > 30 || eUpperFalsePos+eLowerFalsePos > 55 {
		t.Fatalf("exact-rational e-process false crossings upper=%d lower=%d exceeded alpha=0.05 on %d null trials",
			eUpperFalsePos, eLowerFalsePos, trials)
	}
}
