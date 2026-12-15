package reference

import (
	"strings"
	"testing"
)

func TestPreflightUsesDepthSpecificPrefillRateNotShortPromptRate(t *testing.T) {
	base := sealedPlan(t, "2024-01-01", fakeSHA("artifact"))
	base.ContextCap = 131072
	base.TaskWallSeconds = 600
	base.WallBudgetSeconds = int64(len(base.Instances)) * 600
	base.PromptTokens = 200000
	base.CompletionTokens = 1000
	base.PrefillTokensPerSecond = 490 // short-prompt 2K rate (409s + 10s = 419s <= 600s)
	base.DecodeTokensPerSecond = 100

	// 1. Short-prompt measurement context below ContextCap without depth-specific rate is refused.
	shortOnly := base
	shortOnly.PrefillMeasuredAtContext = 2048
	shortOnly.PlanSHA256, shortOnly.ManifestSHA256, shortOnly.HarnessBindingSHA256 = "", "", ""
	sealedShort, err := NewPlan(shortOnly)
	if err != nil {
		t.Fatalf("NewPlan shortOnly: %v", err)
	}
	if err := Preflight(sealedShort, ready(sealedShort)); err == nil || !strings.Contains(err.Error(), "below the plan context cap") {
		t.Fatalf("short-prompt prefill rate should be refused, got err=%v", err)
	}

	// 2. Depth-specific rate at cap (228 tok/s) projects 878s + 10s = 888s > 600s -> refused!
	withCapRate := base
	withCapRate.PrefillMeasuredAtContext = 2048
	withCapRate.PrefillAtCapTokensPerSecond = 228
	withCapRate.PlanSHA256, withCapRate.ManifestSHA256, withCapRate.HarnessBindingSHA256 = "", "", ""
	sealedSlow, err := NewPlan(withCapRate)
	if err != nil {
		t.Fatalf("NewPlan withCapRate: %v", err)
	}
	perTask, _, err := ProjectTaskSeconds(sealedSlow)
	if err != nil || perTask != 888 {
		t.Fatalf("ProjectTaskSeconds = %d err=%v, want 888", perTask, err)
	}
	if err := Preflight(sealedSlow, ready(sealedSlow)); err == nil || !strings.Contains(err.Error(), "task_wall_seconds") {
		t.Fatalf("depth-specific rate exceeding task_wall_seconds should refuse, got err=%v", err)
	}

	// 3. Raising task_wall_seconds and wall_budget_seconds to cover the depth-specific rate passes.
	withCapRate.TaskWallSeconds = 900
	withCapRate.WallBudgetSeconds = int64(len(withCapRate.Instances)) * 900
	sealedOK, err := NewPlan(withCapRate)
	if err != nil {
		t.Fatalf("NewPlan sealedOK: %v", err)
	}
	if err := Preflight(sealedOK, ready(sealedOK)); err != nil {
		t.Fatalf("sufficient budget at depth-specific rate refused: %v", err)
	}
}

func TestHarnessSystemPromptOverheadAccountsColdTurnsAndBindsHarnessDigest(t *testing.T) {
	base := sealedPlan(t, "2024-01-01", fakeSHA("artifact"))
	base.PromptTokens = 5000
	base.CompletionTokens = 100
	base.PrefillTokensPerSecond = 100
	base.DecodeTokensPerSecond = 100
	base.TaskWallSeconds = 60
	base.WallBudgetSeconds = int64(len(base.Instances)) * 60
	base.PlanSHA256, base.ManifestSHA256, base.HarnessBindingSHA256 = "", "", ""
	noOverhead, err := NewPlan(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := Preflight(noOverhead, ready(noOverhead)); err != nil {
		t.Fatalf("baseline without overhead failed: %v", err)
	}

	// Adding 3,000-token harness system prompt paid over 3 cold turns adds 9,000 tokens
	// (90s at 100 tok/s -> 141s per task > 60s task_wall_seconds) and changes HarnessBindingSHA256.
	withOverhead := base
	withOverhead.HarnessSystemPromptTokens = 3000
	withOverhead.ColdTurns = 3
	sealedOverhead, err := NewPlan(withOverhead)
	if err != nil {
		t.Fatal(err)
	}
	if sealedOverhead.HarnessBindingSHA256 == noOverhead.HarnessBindingSHA256 {
		t.Fatal("harness system prompt overhead did not enter HarnessBindingSHA256")
	}
	perTask, _, err := ProjectTaskSeconds(sealedOverhead)
	if err != nil || perTask != 141 {
		t.Fatalf("perTask = %d err=%v, want 141", perTask, err)
	}
	if err := Preflight(sealedOverhead, ready(sealedOverhead)); err == nil {
		t.Fatal("plan exceeding task_wall_seconds after harness system prompt overhead was accepted")
	}
}

func TestResolvedDidNotStopRemainsSeparateFromResolvedAndTimeout(t *testing.T) {
	plan := sealedPlan(t, "2024-01-01", fakeSHA("artifact"))
	rows := rowsLike(plan, OutcomeResolved)
	rows[0].Verdict = OutcomeResolvedDidNotStop
	rows[1].Verdict = OutcomeTimeout
	rows[2].Verdict = OutcomeUnresolved

	result := mustAnalyze(t, plan, rows)
	if err := result.Validate(); err != nil {
		t.Fatalf("result.Validate failed: %v", err)
	}
	if result.Clean.ResolvedDidNotStop != 1 {
		t.Fatalf("ResolvedDidNotStop = %d, want 1", result.Clean.ResolvedDidNotStop)
	}
	if result.Clean.Timeout != 1 {
		t.Fatalf("Timeout = %d, want 1 (must stay separate from resolved_did_not_stop)", result.Clean.Timeout)
	}
	wantCleanResolved := len(plan.Instances) - 3
	if result.Clean.Resolved != wantCleanResolved || result.CleanRate.Denominator != wantCleanResolved+1 {
		t.Fatalf("resolved_did_not_stop conflated into clean resolved or denominator: counts=%+v rate=%+v", result.Clean, result.CleanRate)
	}
	if result.Tasks[0].Outcome != OutcomeResolvedDidNotStop || result.Tasks[1].Outcome != OutcomeTimeout {
		t.Fatalf("task outcomes = %s, %s", result.Tasks[0].Outcome, result.Tasks[1].Outcome)
	}
}

func TestUnixSocketRelayBindingValidationAndHarnessDigest(t *testing.T) {
	base := sealedPlan(t, "2024-01-01", fakeSHA("artifact"))
	base.PlanSHA256, base.ManifestSHA256, base.HarnessBindingSHA256 = "", "", ""

	goodRelay := &EndpointRelayBinding{
		Profile:            RelayProfileBwrapUnshareAll,
		UnshareAll:         true,
		SocketPath:         "/run/fitr-relay/llama.sock",
		TargetEndpointID:   fakeSHA("local-llama-server"),
		VerifierSeesSocket: false,
	}
	withRelay := base
	withRelay.EndpointRelay = goodRelay
	sealedRelay, err := NewPlan(withRelay)
	if err != nil {
		t.Fatalf("valid unix-socket relay refused: %v", err)
	}
	if err := Preflight(sealedRelay, ready(sealedRelay)); err != nil {
		t.Fatalf("preflight with valid relay failed: %v", err)
	}
	plainPlan, err := NewPlan(base)
	if err != nil {
		t.Fatal(err)
	}
	if sealedRelay.HarnessBindingSHA256 == plainPlan.HarnessBindingSHA256 {
		t.Fatal("endpoint relay binding did not change HarnessBindingSHA256")
	}

	// Negative relay cases: missing --unshare-all, verifier sees socket, relative or
	// traversal path, non-sha256 target endpoint, unknown profile.
	badRelays := []*EndpointRelayBinding{
		{Profile: RelayProfileBwrapUnshareAll, UnshareAll: false, SocketPath: "/run/a.sock", TargetEndpointID: fakeSHA("t")},
		{Profile: RelayProfileBwrapUnshareAll, UnshareAll: true, SocketPath: "/run/a.sock", TargetEndpointID: fakeSHA("t"), VerifierSeesSocket: true},
		{Profile: RelayProfileBwrapUnshareAll, UnshareAll: true, SocketPath: "relative.sock", TargetEndpointID: fakeSHA("t")},
		{Profile: RelayProfileBwrapUnshareAll, UnshareAll: true, SocketPath: "/run/../escape.sock", TargetEndpointID: fakeSHA("t")},
		{Profile: RelayProfileBwrapUnshareAll, UnshareAll: true, SocketPath: "/run/a.sock", TargetEndpointID: "http://127.0.0.1:8080"},
		{Profile: "docker-host-gateway", UnshareAll: true, SocketPath: "/run/a.sock", TargetEndpointID: fakeSHA("t")},
	}
	for i, bad := range badRelays {
		draft := base
		draft.EndpointRelay = bad
		if _, err := NewPlan(draft); err == nil {
			t.Fatalf("bad relay case %d unexpectedly sealed: %+v", i, bad)
		}
	}
}
