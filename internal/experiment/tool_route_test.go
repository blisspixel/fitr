package experiment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/openaicompat"
)

func buildTestToolRoutePlan(t *testing.T, backend, armBMode string, numFamilies, instPerFam, aaPairs int) ToolRoutePlan {
	t.Helper()
	armA, armB, err := DefaultToolRoutePair(backend, armBMode, "", nil)
	if err != nil {
		t.Fatalf("DefaultToolRoutePair: %v", err)
	}
	families, pairs := buildTestToolRoutePairs(numFamilies, instPerFam, aaPairs)
	plan, err := NewToolRoutePlan(ToolRoutePlanSpec{
		Model: "qwen3:8b", Backend: backend, RuntimeBuild: backend + " test-build",
		ArtifactDigest: OutputDigest("artifact"), Context: 8192, NumPredict: 512,
		Sampling:              PromptRenderSampling{Temperature: 0, TopK: 1, Seed: 42, RepeatPenalty: 1.0, NumPredict: 512},
		ArmA:                  armA,
		ArmB:                  armB,
		Families:              families,
		InstancesPerFamily:    instPerFam,
		AAControlPairs:        aaPairs,
		McNemarAlpha:          DefaultToolRouteMcNemarAlpha,
		MinDiscordantFamilies: min(3, numFamilies),
		Seed:                  7,
		VerifierDigest:        OutputDigest("verifier"),
		Pairs:                 pairs,
	})
	if err != nil {
		t.Fatalf("NewToolRoutePlan: %v", err)
	}
	return plan
}

func buildTestToolRoutePairs(numFamilies, instPerFam, aaPairs int) ([]string, []ToolRoutePairPlan) {
	families := make([]string, numFamilies)
	for i := range numFamilies {
		families[i] = fmt.Sprintf("tool_fam_%02d", i+1)
	}
	pairs := make([]ToolRoutePairPlan, 0, numFamilies*instPerFam+aaPairs)
	for i, fam := range families {
		need := "tool_calling"
		if i%2 == 1 {
			need = "tool_restraint"
		}
		for inst := 1; inst <= instPerFam; inst++ {
			pairs = append(pairs, ToolRoutePairPlan{
				PairID: fmt.Sprintf("%s#%d", fam, inst), Kind: ToolRouteKindPaired,
				Family: fam, Need: need, Instance: inst, Seed: uint64(100*i + inst),
				PromptSHA256: OutputDigest(fmt.Sprintf("prompt:%s:%d", fam, inst)),
			})
		}
	}
	for i := range aaPairs {
		fam := families[i%len(families)]
		pairs = append(pairs, ToolRoutePairPlan{
			PairID: fmt.Sprintf("aa:%s#%d", fam, i+1), Kind: ToolRouteKindAAControl,
			Family: fam, Need: "tool_calling", Instance: i + 1, Seed: uint64(9000 + i),
			PromptSHA256: OutputDigest(fmt.Sprintf("aa:%s:%d", fam, i+1)),
		})
	}
	return families, pairs
}

func makeAllPassingToolRouteObs(plan ToolRoutePlan) []ToolRouteObservation {
	obs := make([]ToolRouteObservation, 0, 2*len(plan.Pairs))
	idx := 1
	for _, pair := range plan.Pairs {
		for slot := 1; slot <= 2; slot++ {
			arm := expectedToolRouteArm(pair.Order, slot)
			pt, ot := 80, 16
			obs = append(obs, ToolRouteObservation{
				PairID:         pair.PairID,
				Kind:           pair.Kind,
				Family:         pair.Family,
				Arm:            arm,
				Slot:           slot,
				OrderIndex:     idx,
				Outcome:        ToolRouteOutcomePass,
				DoneReason:     "stop",
				PromptTokens:   &pt,
				OutputTokens:   &ot,
				ClientDerived:  arm == ToolRouteArmB && plan.ArmB.Stream,
				VerifierDigest: plan.VerifierDigest,
			})
			idx++
		}
	}
	return obs
}

func TestToolRoutePlanAgreementAndReplayRoundTrip(t *testing.T) {
	plan := buildTestToolRoutePlan(t, "ollama", ToolRouteArmBModeOAIStream, 4, 4, 4)
	obs := makeAllPassingToolRouteObs(plan)
	rep, err := DeriveToolRouteReport(plan, obs)
	if err != nil {
		t.Fatalf("DeriveToolRouteReport: %v", err)
	}
	if rep.Status != ToolRouteStatusAgreed || rep.PilotDecision != ToolRouteDecisionNoGo {
		t.Fatalf("status=%s decision=%s, want agreed/no_go", rep.Status, rep.PilotDecision)
	}
	if rep.Paired.GradedPairs != 16 || rep.Paired.BothPass != 16 || rep.AAControl == nil || rep.AAControl.Noisy {
		t.Fatalf("paired=%+v aa=%+v", rep.Paired, rep.AAControl)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	replayed, err := ReplayToolRouteReport(raw)
	if err != nil {
		t.Fatalf("ReplayToolRouteReport: %v", err)
	}
	if replayed.ReportSHA256 != rep.ReportSHA256 {
		t.Fatalf("replayed digest mismatch")
	}

	// Tampering detection.
	tampered := strings.Replace(string(raw), `"status":"agreed"`, `"status":"diverged"`, 1)
	if _, err := ReplayToolRouteReport([]byte(tampered)); err == nil {
		t.Fatal("ReplayToolRouteReport accepted tampered status")
	}
	dupKey := strings.Replace(string(raw), `"status":"agreed"`, `"status":"agreed","status":"agreed"`, 1)
	if _, err := ReplayToolRouteReport([]byte(dupKey)); err == nil {
		t.Fatal("ReplayToolRouteReport accepted duplicate JSON key")
	}
}

func TestToolRouteMultiFamilyDivergenceGo(t *testing.T) {
	plan := buildTestToolRoutePlan(t, "llama-server", ToolRouteArmBModeOAIStream, 4, 4, 4)
	obs := makeAllPassingToolRouteObs(plan)
	flipped := 0
	for i := range obs {
		if obs[i].Kind == ToolRouteKindPaired && obs[i].Arm == ToolRouteArmB && (obs[i].OrderIndex/2)%2 == 0 && flipped < 8 {
			obs[i].Outcome = ToolRouteOutcomeFail
			obs[i].FailureMode = "prose_channel"
			flipped++
		}
	}
	rep, err := DeriveToolRouteReport(plan, obs)
	if err != nil {
		t.Fatalf("DeriveToolRouteReport: %v", err)
	}
	if rep.Status != ToolRouteStatusDiverged || rep.PilotDecision != ToolRouteDecisionGo {
		t.Fatalf("status=%s decision=%s paired=%+v", rep.Status, rep.PilotDecision, rep.Paired)
	}
	if !rep.Paired.ClearsThreshold || rep.Paired.DiscordantFamilies < 3 || rep.Paired.ArmBOnlyFailureModes["prose_channel"] != 8 {
		t.Fatalf("paired = %+v", rep.Paired)
	}
}

func TestToolRouteSingleFamilyFindingNoGo(t *testing.T) {
	plan := buildTestToolRoutePlan(t, "llama-server", ToolRouteArmBModeOAIStream, 4, 8, 2)
	obs := makeAllPassingToolRouteObs(plan)
	for i := range obs {
		if obs[i].Kind == ToolRouteKindPaired && obs[i].Arm == ToolRouteArmB && obs[i].Family == "tool_fam_01" {
			obs[i].Outcome = ToolRouteOutcomeFail
			obs[i].FailureMode = "bad_json"
		}
	}
	rep, err := DeriveToolRouteReport(plan, obs)
	if err != nil {
		t.Fatalf("DeriveToolRouteReport: %v", err)
	}
	if rep.Status != ToolRouteStatusFamilyFinding || rep.PilotDecision != ToolRouteDecisionNoGo {
		t.Fatalf("status=%s decision=%s paired=%+v", rep.Status, rep.PilotDecision, rep.Paired)
	}
	if rep.Paired.DiscordantFamilies != 1 || len(rep.Paired.FamilyFindings) != 1 {
		t.Fatalf("expected single family finding, got %+v", rep.Paired)
	}
}

func TestToolRouteDiscordantAAControlInconclusive(t *testing.T) {
	plan := buildTestToolRoutePlan(t, "openai", ToolRouteArmBModeOAIStream, 4, 4, 4)
	obs := makeAllPassingToolRouteObs(plan)
	for i := range obs {
		if obs[i].Kind == ToolRouteKindAAControl && obs[i].Arm == ToolRouteArmARepeat {
			obs[i].Outcome = ToolRouteOutcomeFail
			obs[i].FailureMode = "wrong_value"
			break
		}
	}
	rep, err := DeriveToolRouteReport(plan, obs)
	if err != nil {
		t.Fatalf("DeriveToolRouteReport: %v", err)
	}
	if rep.Status != ToolRouteStatusInconclusive || rep.PilotDecision != ToolRouteDecisionInconclusive {
		t.Fatalf("status=%s decision=%s", rep.Status, rep.PilotDecision)
	}
	if rep.AAControl == nil || !rep.AAControl.Noisy || rep.AAControl.DiscordantPairs != 1 {
		t.Fatalf("aa_control = %+v", rep.AAControl)
	}
}

func TestToolRouteFaultStopsEarlyAndSeparatesFromQuality(t *testing.T) {
	plan := buildTestToolRoutePlan(t, "ollama", ToolRouteArmBModeNativeStream, 3, 2, 2)
	obs := makeAllPassingToolRouteObs(plan)
	faultIdx := -1
	for i := range obs {
		if obs[i].Arm == ToolRouteArmB {
			faultIdx = i
			obs[i].Outcome = ToolRouteOutcomeRouteFault
			obs[i].FaultClass = ToolRouteFaultStreamTruncated
			obs[i].DoneReason = ""
			obs[i].PromptTokens = nil
			obs[i].OutputTokens = nil
			break
		}
	}
	for i := faultIdx + 1; i < len(obs); i++ {
		obs[i].Outcome = ToolRouteOutcomeSkippedFault
		obs[i].DoneReason = ""
		obs[i].PromptTokens = nil
		obs[i].OutputTokens = nil
	}
	rep, err := DeriveToolRouteReport(plan, obs)
	if err != nil {
		t.Fatalf("DeriveToolRouteReport: %v", err)
	}
	if rep.Status != ToolRouteStatusRouteFault || rep.PilotDecision != ToolRouteDecisionGo {
		t.Fatalf("status=%s decision=%s, want route_fault/go", rep.Status, rep.PilotDecision)
	}
	if rep.RouteFault == nil || !rep.RouteFault.StoppedEarly || rep.RouteFault.ArmBFaults != 1 || rep.RouteFault.ArmAFaults != 0 {
		t.Fatalf("route_fault = %+v", rep.RouteFault)
	}
	if !strings.Contains(rep.RouteFault.RestartAdvisory, "restart") {
		t.Fatalf("missing manual restart advisory: %+v", rep.RouteFault)
	}
	if rep.ArmB.Failed != 0 || rep.ArmB.RouteFaults != 1 {
		t.Fatalf("route fault leaked into quality failure: %+v", rep.ArmB)
	}

	// Resuming after a route fault must be rejected.
	badObs := append([]ToolRouteObservation(nil), obs...)
	badObs[faultIdx+1].Outcome = ToolRouteOutcomePass
	if _, err := DeriveToolRouteReport(plan, badObs); err == nil {
		t.Fatal("accepted observation after route fault")
	}
}

func TestClassifyToolRouteErrorCategories(t *testing.T) {
	cases := []struct {
		err       error
		wantOut   string
		wantClass string
	}{
		{errors.New("ollama 400: model does not support tools"), ToolRouteOutcomeUnsupported, ""},
		{&openaicompat.APIError{StatusCode: 404, Message: "not found"}, ToolRouteOutcomeUnsupported, ""},
		{&openaicompat.APIError{StatusCode: 500, Message: "boom"}, ToolRouteOutcomeRouteFault, ToolRouteFaultHTTP},
		{context.DeadlineExceeded, ToolRouteOutcomeRouteFault, ToolRouteFaultTimeout},
		{errors.New("chat SSE stream ended before [DONE]"), ToolRouteOutcomeRouteFault, ToolRouteFaultStreamTruncated},
		{errors.New("chat SSE tool_call index 0 missing (dropped stream frame)"), ToolRouteOutcomeRouteFault, ToolRouteFaultStreamTruncated},
		{errors.New("chat SSE stream contains data after [DONE]"), ToolRouteOutcomeRouteFault, ToolRouteFaultStreamProtocol},
		{errors.New("decode chat SSE chunk: bad json"), ToolRouteOutcomeRouteFault, ToolRouteFaultStreamMalformed},
		{errors.New("ollama chat stream ended before a terminal frame"), ToolRouteOutcomeRouteFault, ToolRouteFaultStreamTruncated},
		{errors.New("dial tcp 127.0.0.1:11434: connection refused"), ToolRouteOutcomeRouteFault, ToolRouteFaultTransport},
	}
	for _, tc := range cases {
		out, cls := ClassifyToolRouteError(tc.err)
		if out != tc.wantOut || cls != tc.wantClass {
			t.Errorf("ClassifyToolRouteError(%v) = (%q, %q), want (%q, %q)", tc.err, out, cls, tc.wantOut, tc.wantClass)
		}
	}
}
