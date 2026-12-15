package decision

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingRoundTripper struct {
	calls int
}

func (f *failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls++
	return nil, http.ErrHandlerTimeout
}

func responseIdentityFixtureEnv(t *testing.T) (InstallationIdentity, []RequalificationClaimInput, *failingRoundTripper, string) {
	t.Helper()
	t.Setenv("FITR_BACKEND", "invalid-must-not-be-used")
	resultsRoot := t.TempDir()
	t.Setenv("FITR_RESULTS", resultsRoot)
	origTransport := http.DefaultTransport
	guard := &failingRoundTripper{}
	http.DefaultTransport = guard
	t.Cleanup(func() { http.DefaultTransport = origTransport })

	priorID := InstallationIdentity{
		Runtime:          IdentityFact{State: FactObserved, Value: "hosted-api"},
		EffectiveContext: IdentityFact{State: FactObserved, Value: "32768"},
		Harness:          IdentityFact{State: FactObserved, Value: "fitr 0.11.27"},
	}
	claims := []RequalificationClaimInput{
		{ID: "remote_task_quality", DependsOn: []string{ReportedModelVersionField, "harness", "effective_context"}},
		{ID: "harness_protocol", DependsOn: []string{"harness"}},
	}
	return priorID, claims, guard, resultsRoot
}

func assertZeroProviderAndStoreSideEffects(t *testing.T, guard *failingRoundTripper, resultsRoot string) {
	t.Helper()
	if guard.calls != 0 {
		t.Fatalf("provider network calls = %d, want 0", guard.calls)
	}
	entries, err := os.ReadDir(resultsRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("fixture mutated results/selection directory %s: entries=%d err=%v", filepath.Base(resultsRoot), len(entries), err)
	}
}

func TestOfflineResponseModelIdentityMatchingEnvelope(t *testing.T) {
	priorID, claims, guard, resultsRoot := responseIdentityFixtureEnv(t)
	const qualifiedVersion = "gemini-2.5-pro-preview-05-06"
	env, err := DecodeResponseEnvelope([]byte(`{
		"requested_alias": "gemini-2.5-pro",
		"lane": "api/v1beta/generateContent",
		"http_status": 200,
		"responseId": "resp-match-01",
		"modelVersion": "gemini-2.5-pro-preview-05-06"
	}`))
	if err != nil {
		t.Fatalf("DecodeResponseEnvelope: %v", err)
	}
	rep, err := EvaluateResponseModelIdentity(ResponseIdentityInput{
		PriorQualifiedVersion: qualifiedVersion, PriorHistoricalPass: true,
		PriorIdentity: priorID, CurrentIdentity: priorID, FreshnessValid: true,
		Claims: claims, Response: env,
	})
	if err != nil || rep.CurrentState != ResponseIdentityStateEligible || !rep.HistoricalPassPreserved ||
		rep.IsWeightDigest || rep.Scope != ResponseIdentityScope || rep.Requalification.Next != nil {
		t.Fatalf("unexpected matching evaluation: %+v err=%v", rep, err)
	}

	staleFreshness, err := EvaluateResponseModelIdentity(ResponseIdentityInput{
		PriorQualifiedVersion: qualifiedVersion, PriorHistoricalPass: true,
		PriorIdentity: priorID, CurrentIdentity: priorID, FreshnessValid: false,
		Claims: claims, Response: env,
	})
	if err != nil || staleFreshness.CurrentState != ResponseIdentityStateUnres || !staleFreshness.HistoricalPassPreserved {
		t.Fatalf("expired freshness must stay unresolved while keeping historical pass: %+v err=%v", staleFreshness, err)
	}

	changedHarness := priorID
	changedHarness.Harness = IdentityFact{State: FactObserved, Value: "fitr 0.11.28"}
	depDrift, err := EvaluateResponseModelIdentity(ResponseIdentityInput{
		PriorQualifiedVersion: qualifiedVersion, PriorHistoricalPass: true,
		PriorIdentity: priorID, CurrentIdentity: changedHarness, FreshnessValid: true,
		Claims: claims, Response: env,
	})
	if err != nil || depDrift.CurrentState != ResponseIdentityStateStale || depDrift.Requalification.Next == nil {
		t.Fatalf("other dependency change must invalidate eligibility: %+v err=%v", depDrift, err)
	}
	assertZeroProviderAndStoreSideEffects(t, guard, resultsRoot)
}

func TestOfflineResponseModelIdentityDifferingEnvelope(t *testing.T) {
	priorID, claims, guard, resultsRoot := responseIdentityFixtureEnv(t)
	env, err := DecodeResponseEnvelope([]byte(`{
		"requested_alias": "gemini-2.5-pro",
		"lane": "api/v1beta/generateContent",
		"http_status": 200,
		"responseId": "resp-diff-02",
		"modelVersion": "gemini-2.5-pro-preview-06-05"
	}`))
	if err != nil {
		t.Fatalf("DecodeResponseEnvelope: %v", err)
	}
	rep, err := EvaluateResponseModelIdentity(ResponseIdentityInput{
		PriorQualifiedVersion: "gemini-2.5-pro-preview-05-06", PriorHistoricalPass: true,
		PriorIdentity: priorID, CurrentIdentity: priorID, FreshnessValid: true,
		Claims: claims, Response: env,
	})
	if err != nil || rep.CurrentState != ResponseIdentityStateStale || !rep.HistoricalPassPreserved || rep.IsWeightDigest {
		t.Fatalf("expected stale with historical pass preserved: %+v err=%v", rep, err)
	}
	if rep.RequestedAlias != "gemini-2.5-pro" || rep.ReportedModelVersion != "gemini-2.5-pro-preview-06-05" {
		t.Fatalf("requested alias and reported version were conflated: %+v", rep)
	}
	if rep.Requalification.Claims[0].State != RequalifyStale || rep.Requalification.Claims[1].State != RequalifyValid {
		t.Fatalf("unexpected claim states: %+v", rep.Requalification.Claims)
	}
	if rep.Requalification.Next == nil || rep.Requalification.Next.Code != RequalifyFreshConfirmation ||
		len(rep.Requalification.Next.Claims) != 1 || rep.Requalification.Next.Claims[0] != "remote_task_quality" {
		t.Fatalf("bounded requalification plan wrong: %+v", rep.Requalification.Next)
	}
	assertZeroProviderAndStoreSideEffects(t, guard, resultsRoot)
}

func TestOfflineResponseModelIdentityMissingEnvelopeWithRouteDoc(t *testing.T) {
	priorID, claims, guard, resultsRoot := responseIdentityFixtureEnv(t)
	env, err := DecodeResponseEnvelope([]byte(`{
		"requested_alias": "gemini-2.5-pro",
		"lane": "api/v1beta/generateContent",
		"http_status": 200,
		"responseId": "resp-missing-03",
		"route_doc": {
			"alias": "gemini-2.5-pro",
			"dated": "2026-12-01",
			"documented_target": "gemini-2.5-pro-preview-06-05",
			"source": "https://ai.google.dev/gemini-api/docs/deprecations"
		}
	}`))
	if err != nil {
		t.Fatalf("DecodeResponseEnvelope: %v", err)
	}
	rep, err := EvaluateResponseModelIdentity(ResponseIdentityInput{
		PriorQualifiedVersion: "gemini-2.5-pro-preview-05-06", PriorHistoricalPass: true,
		PriorIdentity: priorID, CurrentIdentity: priorID, FreshnessValid: true,
		Claims: claims, Response: env,
	})
	if err != nil || rep.CurrentState != ResponseIdentityStateUnres ||
		rep.ReportedIdentityState != ReportedIdentityMissing || rep.ReportedModelVersion != "" ||
		!rep.RouteDocJustifiesRecheck || !rep.HistoricalPassPreserved || rep.Scope != ResponseIdentityScope {
		t.Fatalf("missing reported identity not kept unresolved/distinct from route_doc: %+v err=%v", rep, err)
	}
	if rep.Requalification.Claims[0].State != RequalifyUnresolved ||
		!strings.Contains(rep.Reason, "does not fill missing response-bound identity") {
		t.Fatalf("dependent claim or reason wrong: %+v", rep)
	}
	assertZeroProviderAndStoreSideEffects(t, guard, resultsRoot)
}

func TestDecodeResponseEnvelopeRejectsMalformedInputs(t *testing.T) {
	bad := []string{
		``,
		`{"requested_alias":"a","lane":"l","http_status":200,"responseId":"r","unknown":true}`,
		`{"requested_alias":"a","requested_alias":"b","lane":"l","http_status":200,"responseId":"r"}`,
		`{"requested_alias":"a","lane":"l","http_status":100,"responseId":"r"}`,
		`{"requested_alias":"a","lane":"l","http_status":200,"responseId":"r","route_doc":{"alias":"a","dated":"not-a-date","documented_target":"t","source":"s"}}`,
		`{"requested_alias":"a","lane":"l","http_status":200,"responseId":"r"} {}`,
	}
	for _, raw := range bad {
		if _, err := DecodeResponseEnvelope([]byte(raw)); err == nil {
			t.Fatalf("expected error for malformed envelope: %s", raw)
		}
	}
}
