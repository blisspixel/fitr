package workload

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func TestHarnessBindingRoundTripAndEgressSeparation(t *testing.T) {
	modelDigest := "sha256:" + strings.Repeat("a", 64)
	relayTarget := "sha256:" + strings.Repeat("b", 64)

	unixBinding := HarnessBinding{
		Schema: HarnessBindingSchema,
		Overhead: &HarnessOverhead{
			SystemPromptTokens: intPtr(3420),
			ToolSchemaTokens:   intPtr(1850),
			TokenizerSource:    "runtime_tokenizer",
			BoundModelDigest:   modelDigest,
		},
		Compaction: &CompactionConfig{
			TriggerRatio:  floatPtr(0.50),
			TriggerTokens: intPtr(120000),
			Policy:        "forced-split-summary",
		},
		SandboxEgress: &SandboxEgressProfile{
			Sandbox:             "bubblewrap",
			NetworkIsolated:     true,
			EgressMode:          EgressUnixSocketRelay,
			SocketPath:          "/run/fitr-relay/llm.sock",
			RelayTargetEndpoint: relayTarget,
			VerifierSeesEgress:  false,
		},
	}

	raw, err := json.Marshal(unixBinding)
	if err != nil {
		t.Fatalf("marshal harness binding: %v", err)
	}
	var decoded HarnessBinding
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal harness binding: %v", err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("decoded binding failed validate: %v", err)
	}
	digestA, err := unixBinding.Digest()
	if err != nil {
		t.Fatalf("digestA: %v", err)
	}
	digestDecoded, err := decoded.Digest()
	if err != nil || digestA != digestDecoded {
		t.Fatalf("round-trip digest mismatch: %s vs %s (err=%v)", digestA, digestDecoded, err)
	}

	// Same harness with a different egress path must be a different experiment!
	hostGatewayBinding := unixBinding
	egressCopy := *unixBinding.SandboxEgress
	egressCopy.EgressMode = EgressHostGateway
	egressCopy.SocketPath = ""
	hostGatewayBinding.SandboxEgress = &egressCopy
	digestB, err := hostGatewayBinding.Digest()
	if err != nil {
		t.Fatalf("digestB: %v", err)
	}
	if digestA == digestB {
		t.Fatal("different egress paths produced identical harness binding digest")
	}
}

func TestHarnessBindingRejectsInvalidEgressAndCompaction(t *testing.T) {
	relayTarget := "sha256:" + strings.Repeat("b", 64)
	badProfiles := []SandboxEgressProfile{
		{Sandbox: "bubblewrap", NetworkIsolated: false, EgressMode: EgressUnixSocketRelay, SocketPath: "/run/a.sock", RelayTargetEndpoint: relayTarget},
		{Sandbox: "bubblewrap", NetworkIsolated: true, EgressMode: EgressUnixSocketRelay, SocketPath: "/run/a.sock", RelayTargetEndpoint: relayTarget, VerifierSeesEgress: true},
		{Sandbox: "bubblewrap", NetworkIsolated: true, EgressMode: EgressUnixSocketRelay, SocketPath: "../escape.sock", RelayTargetEndpoint: relayTarget},
		{Sandbox: "bubblewrap", NetworkIsolated: true, EgressMode: "unknown-mode"},
	}
	for i, p := range badProfiles {
		if err := p.Validate(); err == nil {
			t.Fatalf("bad sandbox profile %d unexpectedly validated: %+v", i, p)
		}
	}
	if err := (CompactionConfig{TriggerRatio: floatPtr(1.5)}).Validate(); err == nil {
		t.Fatal("trigger_ratio > 1 unexpectedly validated")
	}
}

func TestTrialOutcomeSeparationAndHistoricalOmitEmpty(t *testing.T) {
	// 1. Historical pi-workspace plans and trials omit all new fields so signed bytes stay exact.
	sealed := piTestPlan(t, PiProviderLocal, 1)
	planJSON, err := json.Marshal(sealed.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(planJSON), "harness_binding") {
		t.Fatalf("default pi plan unexpectedly serialized harness_binding: %s", planJSON)
	}
	bundle, err := sealed.Run(context.Background(), &scriptedWorkflowBackend{responses: piHappyMessages()})
	if err != nil {
		t.Fatal(err)
	}
	trialJSON, err := json.Marshal(bundle.Trials[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"outcome_separation", "context_diagnostics"} {
		if strings.Contains(string(trialJSON), key) {
			t.Fatalf("historical trial unexpectedly carried %s: %s", key, trialJSON)
		}
	}

	// 2. Outcome separation distinguishes "resolved and stopped", "resolved but
	// did not stop before limit", and "timed out without resolution".
	cleanResolved := DeriveOutcomeSeparation(true, true, 1)
	if !cleanResolved.VerifierAccepted || !cleanResolved.HarnessEndedBeforeLimit || cleanResolved.ResolvedDidNotStop {
		t.Fatalf("clean resolved wrong: %+v", cleanResolved)
	}
	if err := cleanResolved.Validate(true, 1); err != nil {
		t.Fatalf("clean resolved validate: %v", err)
	}

	resolvedDidNotStop := DeriveOutcomeSeparation(true, false, 2)
	if !resolvedDidNotStop.VerifierAccepted || resolvedDidNotStop.HarnessEndedBeforeLimit || !resolvedDidNotStop.ResolvedDidNotStop || resolvedDidNotStop.ObservedCompactionEvents != 2 {
		t.Fatalf("resolved_did_not_stop wrong: %+v", resolvedDidNotStop)
	}
	if err := resolvedDidNotStop.Validate(true, 2); err != nil {
		t.Fatalf("resolved_did_not_stop validate: %v", err)
	}

	timeoutUnresolved := DeriveOutcomeSeparation(false, false, 0)
	if timeoutUnresolved.VerifierAccepted || timeoutUnresolved.HarnessEndedBeforeLimit || timeoutUnresolved.ResolvedDidNotStop {
		t.Fatalf("timeout unresolved wrong: %+v", timeoutUnresolved)
	}
	if err := timeoutUnresolved.Validate(false, 0); err != nil {
		t.Fatalf("timeout unresolved validate: %v", err)
	}

	// 3. Mismatched verifier or compaction counts fail validation.
	if err := resolvedDidNotStop.Validate(false, 2); err == nil {
		t.Fatal("verifier mismatch passed validation")
	}
	if err := resolvedDidNotStop.Validate(true, 1); err == nil {
		t.Fatal("compaction count mismatch passed validation")
	}
	inconsistent := resolvedDidNotStop
	inconsistent.ResolvedDidNotStop = false
	if err := inconsistent.Validate(true, 2); err == nil {
		t.Fatal("inconsistent resolved_did_not_stop passed validation")
	}
}
