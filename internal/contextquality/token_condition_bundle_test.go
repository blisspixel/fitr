package contextquality

import (
	"encoding/json"
	"strings"
	"testing"
)

func testReservedConditionBundle(t *testing.T) (TokenConditionPlan, TokenConditionBundle) {
	t.Helper()
	plan, err := NewMatchedConditionPlan(TokenConditionPlan{
		TargetUsableInputTokens: 64000,
		Semantics:               SemanticsUsableInput,
		GenerationReserveTokens: 512,
		ReasoningReserveTokens:  256,
		RequestedWindowTokens:   66000,
		Identity:                tokenIdentity(AccountingNative),
	}, IndirectRetrieval, Middle, 7)
	if err != nil {
		t.Fatalf("NewMatchedConditionPlan: %v", err)
	}
	enforced := 66000
	bundle := TokenConditionBundle{
		Schema:               TokenConditionBundleSchema,
		Plan:                 plan,
		Observations:         passConditions(plan, 64000),
		EnforcedWindowTokens: &enforced,
	}
	return plan, bundle
}

func TestMatchedConditionPlanWithReservesAndBundleQualifies(t *testing.T) {
	plan, bundle := testReservedConditionBundle(t)
	if err := plan.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if _, err := NewMatchedConditionPlan(TokenConditionPlan{
		TargetUsableInputTokens: 64000, Semantics: SemanticsUsableInput,
		GenerationReserveTokens: 512, RequestedWindowTokens: 64512,
		Identity: tokenIdentity(AccountingNative),
	}, IndirectRetrieval, Middle, 7); err == nil {
		t.Fatal("window without overhead headroom was accepted")
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := DecodeAndEvaluateConditionBundle(raw)
	if err != nil || rep.State != TokenQualified {
		t.Fatalf("qualifying bundle got state=%s err=%v", rep.State, err)
	}
}

func TestTokenConditionBundleRefusesMismatchCollapseAndTamper(t *testing.T) {
	plan, bundle := testReservedConditionBundle(t)

	mismatched := bundle
	mismatched.Observations = bundle.Observations.Clone()
	mismatched.Observations.Cases[2].PayloadTokens = testInt(64500)
	mismatchedRaw, _ := json.Marshal(mismatched)
	if _, rep, err := DecodeAndEvaluateConditionBundle(mismatchedRaw); err != nil || rep.State != TokenRefused || !strings.Contains(rep.Reason, "mismatched") {
		t.Fatalf("mismatched interference lengths should refuse, got state=%s reason=%q err=%v", rep.State, rep.Reason, err)
	}

	collapsed := bundle
	collapsed.Observations = bundle.Observations.Clone()
	collapsed.Observations.Cases = collapsed.Observations.Cases[:len(collapsed.Observations.Cases)-1]
	collapsedRaw, _ := json.Marshal(collapsed)
	if _, _, err := DecodeAndEvaluateConditionBundle(collapsedRaw); err == nil {
		t.Fatal("collapsed denominator bundle was accepted")
	}

	reducedWin := 65000
	reduced := bundle
	reduced.EnforcedWindowTokens = &reducedWin
	reducedRaw, _ := json.Marshal(reduced)
	if _, rep, err := DecodeAndEvaluateConditionBundle(reducedRaw); err != nil || rep.State != TokenRefused {
		t.Fatalf("reduced enforced window got state=%s err=%v", rep.State, err)
	}

	overflow := bundle
	overflow.Observations = bundle.Observations.Clone()
	overflow.Observations.Cases[1].OverheadTokens = testInt(2000)
	overflowRaw, _ := json.Marshal(overflow)
	if _, rep, err := DecodeAndEvaluateConditionBundle(overflowRaw); err != nil || rep.State != TokenCapacityLimited {
		t.Fatalf("payload+overhead+reserve > window got state=%s err=%v", rep.State, err)
	}

	missingWin := bundle
	missingWin.EnforcedWindowTokens = nil
	missingWinRaw, _ := json.Marshal(missingWin)
	if _, rep, err := DecodeAndEvaluateConditionBundle(missingWinRaw); err != nil || rep.State != TokenMissingAccounting {
		t.Fatalf("missing enforced window got state=%s err=%v", rep.State, err)
	}

	tampered := bundle
	fakeReport := ConditionReport{Schema: TokenConditionReport, State: TokenQualified, PlanSHA256: plan.PlanSHA256}
	tampered.Report = &fakeReport
	tamperedRaw, _ := json.Marshal(tampered)
	if _, _, err := DecodeAndEvaluateConditionBundle(tamperedRaw); err == nil {
		t.Fatal("tampered stored condition report was accepted")
	}
}
