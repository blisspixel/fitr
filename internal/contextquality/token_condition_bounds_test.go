package contextquality

import (
	"math"
	"testing"
)

func TestConditionRejectsImpossibleAccounting(t *testing.T) {
	plan, b := testReservedConditionBundle(t)
	for _, n := range []int{-1, MaxOperatingWindowTokens + 1, math.MaxInt} {
		for _, field := range []string{"payload", "overhead"} {
			set := b.Observations.Clone()
			for i := range set.Cases {
				if field == "payload" {
					set.Cases[i].PayloadTokens = new(n)
				} else {
					set.Cases[i].OverheadTokens = new(n)
				}
			}
			if r, err := QualifyConditions(plan, set); err == nil {
				t.Errorf("%s %d obtained %s", field, n, r.State)
			}
		}
	}
	plan.GenerationReserveTokens = math.MaxInt
	if err := validateConditionReserves(plan); err == nil {
		t.Fatal("generation reserve overflow accepted")
	}
}

func TestConditionRequiresNativeCountsAndHonorsObservedWindow(t *testing.T) {
	for _, source := range []string{AccountingBytePack, AccountingUnknown} {
		plan, err := NewMatchedConditionPlan(TokenConditionPlan{TargetUsableInputTokens: 64000, Semantics: SemanticsUsableInput, Identity: tokenIdentity(source)}, IndirectRetrieval, Middle, 7)
		if err != nil {
			t.Fatal(err)
		}
		r, err := QualifyConditions(plan, passConditions(plan, 64000))
		if err != nil || r.State != TokenMissingAccounting || r.Passed != 0 {
			t.Errorf("source %s state %s passed %d error %v", source, r.State, r.Passed, err)
		}
	}
	p := matchedConditionPlan(t, "")
	b := TokenConditionBundle{Schema: TokenConditionBundleSchema, Plan: p, Observations: passConditions(p, 64000), EnforcedWindowTokens: new(64010)}
	if r, err := EvaluateConditionBundle(b); err != nil || r.State != TokenCapacityLimited {
		t.Errorf("smaller enforced window got %s %v", r.State, err)
	}
}

func TestConditionPreservesUnmeasuredFaults(t *testing.T) {
	p := matchedConditionPlan(t, "")
	for _, state := range []string{CaseTransportFailed, CaseCapacityLimited, CaseNotTested} {
		set := passConditions(p, 64000)
		set.Cases[0] = ConditionObservation{CaseID: p.Cases[0].ID, Outcome: state}
		r, err := QualifyConditions(p, set)
		if err != nil || r.Cases[0].Outcome != state || r.Failed != 0 || r.Unresolved != 1 {
			t.Errorf("lost %s, got %s (%v)", state, r.Cases[0].Outcome, err)
		}
	}
}
