package contextquality

import (
	"bytes"
	"encoding/json"
	"errors"
)

const (
	TokenConditionBundleSchema = "fitr.context-token-account.bundle.v2"
	MaxConditionBundleBytes    = 1 << 20
)

// TokenConditionBundle pairs a sealed fitr.context-token-account.v2 plan with
// recorded cell observations and an optional enforced window observation.
// If Report is stored on the bundle, DecodeAndEvaluateConditionBundle
// recomputes the report from the sealed plan and observations and refuses any
// disagreement.
type TokenConditionBundle struct {
	Schema               string                  `json:"schema"`
	Plan                 TokenConditionPlan      `json:"plan"`
	Observations         ConditionObservationSet `json:"observations"`
	EnforcedWindowTokens *int                    `json:"enforced_window_tokens,omitempty"`
	Report               *ConditionReport        `json:"report,omitempty"`
}

// DecodeAndEvaluateConditionBundle strictly parses a recorded
// fitr.context-token-account.v2 bundle, verifies the sealed plan digest,
// recomputes the matched-condition report, checks enforced window/reserve
// bounds when declared, and rejects any collapsed denominator or stored
// verdict drift.
func DecodeAndEvaluateConditionBundle(data []byte) (TokenConditionBundle, ConditionReport, error) {
	var bundle TokenConditionBundle
	if err := decodeExact(data, MaxConditionBundleBytes, &bundle); err != nil {
		return TokenConditionBundle{}, ConditionReport{}, err
	}
	if bundle.Schema != TokenConditionBundleSchema {
		return TokenConditionBundle{}, ConditionReport{}, errors.New("unsupported token condition bundle schema")
	}
	report, err := EvaluateConditionBundle(bundle)
	if err != nil {
		return TokenConditionBundle{}, ConditionReport{}, err
	}
	if bundle.Report != nil {
		stored, errA := json.Marshal(*bundle.Report)
		derived, errB := json.Marshal(report)
		if errA != nil || errB != nil || !bytes.Equal(stored, derived) {
			return TokenConditionBundle{}, ConditionReport{}, errors.New("stored token condition report does not match its sealed plan and observations")
		}
	}
	return bundle, report, nil
}

// EvaluateConditionBundle derives a ConditionReport from a sealed
// TokenConditionBundle without mutating the bundle or contacting a runtime.
func EvaluateConditionBundle(bundle TokenConditionBundle) (ConditionReport, error) {
	if bundle.EnforcedWindowTokens != nil && (*bundle.EnforcedWindowTokens < 1 || *bundle.EnforcedWindowTokens > MaxOperatingWindowTokens) {
		return ConditionReport{}, errors.New("enforced window tokens is outside the sealed range")
	}
	report, err := QualifyConditions(bundle.Plan, bundle.Observations)
	if err != nil {
		return ConditionReport{}, err
	}
	if (bundle.Plan.RequestedWindowTokens > 0 || bundle.EnforcedWindowTokens != nil) && report.State == TokenQualified {
		if bundle.EnforcedWindowTokens == nil {
			report.State = TokenMissingAccounting
			report.Reason = "enforced window is unobserved for a window-reserved token condition plan"
			report.NextAction = "record the runtime-enforced context window before claiming this target"
			return report, nil
		}
		if *bundle.EnforcedWindowTokens < bundle.Plan.RequestedWindowTokens {
			report.State = TokenRefused
			report.Reason = "observed enforced window is smaller than the sealed requested window"
			report.NextAction = "do not shrink the target, window or reserve to earn a pass"
			return report, nil
		}
		byID, err := conditionObservations(bundle.Plan, bundle.Observations)
		if err != nil {
			return ConditionReport{}, err
		}
		reserve := bundle.Plan.GenerationReserveTokens + bundle.Plan.ReasoningReserveTokens
		if reserveExceedsWindow(report, byID, reserve, *bundle.EnforcedWindowTokens) {
			report.State = TokenCapacityLimited
			report.Reason = "observed payload plus overhead and declared reserve exceed the enforced window"
			report.NextAction = "do not shrink the target, window or reserve to earn a pass"
			return report, nil
		}
	}
	return report, nil
}
