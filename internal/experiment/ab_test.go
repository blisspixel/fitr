package experiment

import (
	"math"
	"testing"
)

func TestABPlanRefusesDifferingDigestsAndCounterbalances(t *testing.T) {
	a := ABEndpointIdentity{Label: "build-a", ArtifactDigest: "sha256:aaa"}
	b := ABEndpointIdentity{Label: "build-b", ArtifactDigest: "sha256:bbb"}
	if _, err := NewABPlan(a, b, []int{0, 32768}, 4, 7); err == nil {
		t.Fatal("expected refusal when artifact digests differ")
	}
	b.ArtifactDigest = a.ArtifactDigest
	plan, err := NewABPlan(a, b, []int{0, 32768}, 4, 7)
	if err != nil {
		t.Fatalf("NewABPlan: %v", err)
	}
	ab, ba := 0, 0
	for _, ord := range plan.RoundOrder {
		switch ord {
		case "AB":
			ab++
		case "BA":
			ba++
		}
	}
	if ab != 2 || ba != 2 {
		t.Fatalf("expected balanced 2 AB and 2 BA rounds, got %v", plan.RoundOrder)
	}
}

func TestAnalyzeABDetectsOrderFlipThermalDriftAndRealImprovement(t *testing.T) {
	a := ABEndpointIdentity{Label: "plain", ArtifactDigest: "sha256:same"}
	b := ABEndpointIdentity{Label: "patched", ArtifactDigest: "sha256:same"}
	plan, err := NewABPlan(a, b, []int{0, 32768}, 4, 7)
	if err != nil {
		t.Fatal(err)
	}
	// Depth 0: real +4 tok/s improvement on B in both orders.
	// Depth 32768: order-driven drift (whichever runs second is +5 faster -> AB: B>A, BA: A>B).
	obs := []ABRoundObservation{
		{Round: 1, Depth: 0, Order: "AB", AValue: 20.0, BValue: 24.1, OtherEndpointIdle: true},
		{Round: 2, Depth: 0, Order: "BA", AValue: 20.2, BValue: 24.0, OtherEndpointIdle: true},
		{Round: 3, Depth: 0, Order: "AB", AValue: 19.9, BValue: 23.8, OtherEndpointIdle: true},
		{Round: 4, Depth: 0, Order: "BA", AValue: 20.1, BValue: 24.2, OtherEndpointIdle: true},

		{Round: 1, Depth: 32768, Order: "AB", AValue: 10.0, BValue: 15.0, OtherEndpointIdle: true},
		{Round: 2, Depth: 32768, Order: "BA", AValue: 15.0, BValue: 10.0, OtherEndpointIdle: true},
		{Round: 3, Depth: 32768, Order: "AB", AValue: 10.2, BValue: 14.8, OtherEndpointIdle: true},
		{Round: 4, Depth: 32768, Order: "BA", AValue: 14.9, BValue: 10.1, OtherEndpointIdle: true},
	}
	rep, err := AnalyzeAB(plan, obs)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Comparisons[0].Verdict != "b_higher" {
		t.Fatalf("depth 0 verdict = %+v, want b_higher", rep.Comparisons[0])
	}
	if rep.Comparisons[1].Verdict != "no_resolved_difference" || !rep.Comparisons[1].OrderSignFlipped {
		t.Fatalf("depth 32768 order flip must yield no_resolved_difference: %+v", rep.Comparisons[1])
	}

	// Non-idle peer endpoint contaminates the depth comparison.
	obs[0].OtherEndpointIdle = false
	contam, _ := AnalyzeAB(plan, obs)
	if contam.Comparisons[0].Verdict != "contaminated" {
		t.Fatalf("expected contaminated verdict, got %+v", contam.Comparisons[0])
	}

	// Counterbalanced confirmation order interleaves candidates instead of blocking.
	sched := CounterbalancedCandidateOrder([]string{"cand-a", "cand-b"}, 2, 1)
	if len(sched) != 4 || sched[0] != "cand-a" || sched[1] != "cand-b" || sched[2] != "cand-b" || sched[3] != "cand-a" {
		t.Fatalf("unexpected counterbalanced schedule: %v", sched)
	}
}

func TestAnalyzeABRejectsNonFiniteAndScheduledEndpointRejectsIntervalOverflow(t *testing.T) {
	a := ABEndpointIdentity{Label: "a", ArtifactDigest: "sha256:same"}
	b := ABEndpointIdentity{Label: "b", ArtifactDigest: "sha256:same"}
	plan, err := NewABPlan(a, b, []int{0}, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	nan := 0.0
	nan = nan / nan
	if _, err := AnalyzeAB(plan, []ABRoundObservation{{Round: 1, Depth: 0, Order: "AB", AValue: nan, BValue: 1, OtherEndpointIdle: true}}); err == nil {
		t.Fatal("expected rejection of NaN A/B observation")
	}
	if _, err := NewScheduledEndpointPlan("http://127.0.0.1:8000", "demo", 20, 1, EndpointScheduleOptions{ArrivalIntervalMS: 1 << 60}); err == nil {
		t.Fatal("expected rejection of overflowing arrival interval")
	}
}

func TestAnalyzeABCrossoverPeriodSeparationAndHolmCorrection(t *testing.T) {
	a := ABEndpointIdentity{Label: "a", ArtifactDigest: "sha256:same"}
	b := ABEndpointIdentity{Label: "b", ArtifactDigest: "sha256:same"}
	// Depths [0, 32768] with 6 counterbalanced rounds (minimum 6 for exact permutation p < 0.05).
	plan, err := NewABPlan(a, b, []int{0, 32768}, 6, 7)
	if err != nil {
		t.Fatal(err)
	}
	var obs []ABRoundObservation
	// Depth 0: true treatment +10 obscured by +12 period drift (AB~+22, BA~-2 -> sign flip in naive diff).
	abVals0 := []float64{21.9, 22.1, 22.0}
	baVals0 := []float64{-2.1, -1.9, -2.0}
	for i := range 3 {
		obs = append(obs,
			ABRoundObservation{Round: 2*i + 1, Depth: 0, Order: "AB", AValue: 20, BValue: 20 + abVals0[i], OtherEndpointIdle: true},
			ABRoundObservation{Round: 2*i + 2, Depth: 0, Order: "BA", AValue: 20, BValue: 20 + baVals0[i], OtherEndpointIdle: true},
		)
	}
	// Depth 32768: consistent positive improvement across all 6 rounds -> exact perm p = 2/64 = 0.03125, Holm p = 0.0625.
	for i := range 3 {
		obs = append(obs,
			ABRoundObservation{Round: 2*i + 1, Depth: 32768, Order: "AB", AValue: 10, BValue: 15.1 + 0.1*float64(i), OtherEndpointIdle: true},
			ABRoundObservation{Round: 2*i + 2, Depth: 32768, Order: "BA", AValue: 10, BValue: 14.9 + 0.1*float64(i), OtherEndpointIdle: true},
		)
	}
	rep, err := AnalyzeAB(plan, obs)
	if err != nil {
		t.Fatal(err)
	}
	c0, c1 := rep.Comparisons[0], rep.Comparisons[1]
	if c0.Crossover == nil || math.Abs(c0.Crossover.TreatmentEstimate-10.0) > 1e-4 ||
		math.Abs(c0.Crossover.PeriodEffect-12.0) > 1e-4 || !c0.Crossover.PeriodEffectDetected || !c0.Crossover.TreatmentSeparable {
		t.Fatalf("depth 0 crossover = %+v", c0.Crossover)
	}
	if c1.HodgesLehmannDiff == nil || math.Abs(*c1.HodgesLehmannDiff-5.1) > 0.3 {
		t.Fatalf("depth 32768 HL = %v", c1.HodgesLehmannDiff)
	}
	if c1.ExactPermP == nil || !c1.ExactPermSeparable || math.Abs(*c1.ExactPermP-0.03125) > 1e-6 {
		t.Fatalf("depth 32768 perm p = %v sep=%v", c1.ExactPermP, c1.ExactPermSeparable)
	}
	if c1.HolmAdjustedPermP == nil || math.Abs(*c1.HolmAdjustedPermP-0.0625) > 1e-6 {
		t.Fatalf("depth 32768 Holm p = %v, want 0.0625", c1.HolmAdjustedPermP)
	}
}
