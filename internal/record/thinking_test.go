package record

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/score"
)

func testCompleteRecordWithThinking(t *testing.T, runID string, advertised *ollama.ThinkingControls, reqOverride string) *Record {
	t.Helper()
	profile := device.Profile{Name: "default", Description: "test", Gates: map[string]device.Gate{}}
	r := manifestRecord("gpt-oss:20b", "2026-12-27T10:00:00Z")
	r.SchemaVersion = EvidenceSchemaVersion
	r.RunID = runID
	r.Profile = profile.Name
	r.TaskPlan = TaskPlan{CheckTrialsLimit: 1}
	r.Checks = []eval.CheckOutcome{{TaskID: "check", Pass: true, Outcome: eval.OutcomePass}}
	normalizeCheckPlanForTest(t, r)
	r.EvidenceCounts = map[string]eval.OutcomeCounts{
		"coding": eval.CountOutcomes(0), "checks": eval.CountOutcomes(1, eval.OutcomePass),
		"tools": eval.CountOutcomes(0), "refusal": eval.CountOutcomes(0), "plumbing": eval.CountOutcomes(0),
		"withdrawal": eval.CountOutcomes(0), "agentic": eval.CountOutcomes(0),
	}
	r.Rep = score.RepetitionMetrics("")
	r.Density = score.InformationDensity("")
	r.ModelMeta.Thinking = advertised.Clone()
	if reqOverride == "ollama" {
		tm, err := NewOllamaThinkingModeReceipt(advertised)
		if err != nil {
			t.Fatal(err)
		}
		r.ThinkingMode = tm
	} else if reqOverride != "" {
		reqVal, err := ollama.ParseThinkingValue(reqOverride)
		if err != nil {
			t.Fatal(err)
		}
		res, err := ollama.ResolveThinking(advertised, reqVal)
		if err != nil {
			t.Fatal(err)
		}
		r.ThinkingMode = &ThinkingModeReceipt{
			Schema:        ThinkingModeSchema,
			Requested:     res.Requested,
			Status:        res.Status,
			Resolved:      res.Resolved,
			CannotDisable: res.CannotDisable,
			Advertised:    advertised.Clone(),
		}
	}
	r.Scorecard = score.Score(r.Measured(), profile)
	addTestFingerprintV2(t, r)
	hashes, err := eval.BuiltinHashes()
	if err != nil {
		t.Fatal(err)
	}
	prov, err := NewRunProvenance(hashes.TaskSetSHA256, hashes.SpecSHA256, profile, CurrentScoringPolicy(), testSoftwareReceipt())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AttachManifest(digestIdentity(t, "gpt-oss:20b", "gpt-oss:20b"), prov); err != nil {
		t.Fatal(err)
	}
	if err := r.CompleteEvidence(profile); err != nil {
		t.Fatalf("CompleteEvidence: %v", err)
	}
	return r
}

func TestThinkingModeReceiptSealingValidationAndLegacyBytes(t *testing.T) {
	gptControls := &ollama.ThinkingControls{
		Values:  []ollama.ThinkingValue{ollama.ThinkingLevel("low"), ollama.ThinkingLevel("medium"), ollama.ThinkingLevel("high")},
		Default: ollama.ThinkingLevel("medium"),
	}
	qwenControls := &ollama.ThinkingControls{
		Values:  []ollama.ThinkingValue{ollama.ThinkingBool(false), ollama.ThinkingBool(true)},
		Default: ollama.ThinkingBool(true),
	}

	gptRec := testCompleteRecordWithThinking(t, "run-gptoss-low-01", gptControls, "ollama")
	if err := gptRec.ValidateEvidenceContract(); err != nil {
		t.Fatalf("gpt-oss record validation failed: %v", err)
	}
	if gptRec.ThinkingMode.Resolved != "low" || !gptRec.ThinkingMode.CannotDisable {
		t.Fatalf("gpt-oss ThinkingMode = %+v", gptRec.ThinkingMode)
	}

	qwenRec := testCompleteRecordWithThinking(t, "run-qwen3-off-01", qwenControls, "ollama")
	if err := qwenRec.ValidateEvidenceContract(); err != nil {
		t.Fatalf("qwen3 record validation failed: %v", err)
	}
	if qwenRec.ThinkingMode.Resolved != "false" || qwenRec.ThinkingMode.CannotDisable {
		t.Fatalf("qwen3 ThinkingMode = %+v", qwenRec.ThinkingMode)
	}

	unadvRec := testCompleteRecordWithThinking(t, "run-legacy-ollama-01", nil, "ollama")
	if err := unadvRec.ValidateEvidenceContract(); err != nil {
		t.Fatalf("not_advertised record validation failed: %v", err)
	}
	if unadvRec.ThinkingMode.Status != ollama.ThinkingStatusNotAdvertised || unadvRec.ThinkingMode.Resolved != "" {
		t.Fatalf("not_advertised ThinkingMode = %+v", unadvRec.ThinkingMode)
	}

	// Absent ThinkingMode keeps signed JSON free of thinking_mode and model_meta.thinking.
	absentRec := testCompleteRecordWithThinking(t, "run-absent-mode-01", nil, "")
	payload, err := absentRec.completedEvidenceJSON(absentRec.Completion.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(payload, []byte(`"thinking_mode"`)) || bytes.Contains(payload, []byte(`"thinking":`)) {
		t.Fatalf("absent thinking mode leaked into signed payload: %s", payload)
	}

	// Tampering with resolved mode or signature must fail verification.
	tampered := *gptRec
	badTM := gptRec.ThinkingMode.Clone()
	badTM.Resolved = "false"
	tampered.ThinkingMode = badTM
	if err := tampered.ValidateEvidenceContract(); err == nil {
		t.Fatal("ValidateEvidenceContract accepted tampered ThinkingMode.Resolved")
	}

	mismatch := *gptRec
	mismatch.ModelMeta.Thinking = qwenControls
	if err := mismatch.ValidateEvidenceContract(); err == nil {
		t.Fatal("ValidateEvidenceContract accepted ModelMeta.Thinking != ThinkingMode.Advertised")
	}

	legacyWithTM := &Record{SchemaVersion: EvidenceSchemaVersion - 1, ThinkingMode: gptRec.ThinkingMode}
	if err := legacyWithTM.ValidateEvidenceContract(); err == nil || !strings.Contains(err.Error(), "thinking mode") {
		t.Fatalf("legacy schema with thinking mode error = %v", err)
	}
}

func TestThinkingModeComparisonProvenanceAndKeys(t *testing.T) {
	gptControls := &ollama.ThinkingControls{
		Values:  []ollama.ThinkingValue{ollama.ThinkingLevel("low"), ollama.ThinkingLevel("medium"), ollama.ThinkingLevel("high")},
		Default: ollama.ThinkingLevel("medium"),
	}
	qwenControls := &ollama.ThinkingControls{
		Values:  []ollama.ThinkingValue{ollama.ThinkingBool(false), ollama.ThinkingBool(true)},
		Default: ollama.ThinkingBool(true),
	}

	recLowA := testCompleteRecordWithThinking(t, "run-cmp-low-001", gptControls, "ollama")
	recLowB := testCompleteRecordWithThinking(t, "run-cmp-low-002", gptControls, "ollama")
	recMedium := testCompleteRecordWithThinking(t, "run-cmp-med-001", gptControls, "medium")
	recFalse := testCompleteRecordWithThinking(t, "run-cmp-off-001", qwenControls, "ollama")
	recUnadv := testCompleteRecordWithThinking(t, "run-cmp-unadv-01", nil, "ollama")
	recAbsentA := testCompleteRecordWithThinking(t, "run-cmp-abs-001", nil, "")
	recAbsentB := testCompleteRecordWithThinking(t, "run-cmp-abs-002", nil, "")

	for _, pair := range [][2]*Record{{recLowA, recLowB}, {recAbsentA, recAbsentB}} {
		if err := ProvenanceCompatibilityError(pair[0], pair[1]); err != nil {
			t.Fatalf("matching reasoning modes rejected: %v", err)
		}
		k0, err0 := pair[0].ComparableDeviceKey()
		k1, err1 := pair[1].ComparableDeviceKey()
		if err0 != nil || err1 != nil || k0 != k1 {
			t.Fatalf("matching modes key mismatch: (%q,%v) vs (%q,%v)", k0, err0, k1, err1)
		}
	}

	for _, tc := range []struct {
		name string
		a, b *Record
	}{
		{"low_vs_medium", recLowA, recMedium},
		{"false_vs_low", recFalse, recLowA},
		{"false_vs_not_advertised", recFalse, recUnadv},
		{"low_vs_not_recorded", recLowA, recAbsentA},
		{"not_advertised_vs_not_recorded", recUnadv, recAbsentA},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ProvenanceCompatibilityError(tc.a, tc.b)
			if err == nil || !strings.Contains(err.Error(), "incompatible reasoning mode") {
				t.Fatalf("ProvenanceCompatibilityError = %v, want incompatible reasoning mode", err)
			}
			kA, errA := tc.a.ComparableDeviceKey()
			kB, errB := tc.b.ComparableDeviceKey()
			if errA != nil || errB != nil || kA == kB {
				t.Fatalf("distinct reasoning modes shared ComparableDeviceKey: (%q,%v) vs (%q,%v)", kA, errA, kB, errB)
			}
		})
	}
}

func TestThinkingModeReceiptErrorPaths(t *testing.T) {
	badReceipts := []*ThinkingModeReceipt{
		{Schema: "wrong", Requested: "false", Status: ollama.ThinkingStatusNotAdvertised},
		{Schema: ThinkingModeSchema, Requested: "", Status: ollama.ThinkingStatusNotAdvertised},
		{Schema: ThinkingModeSchema, Requested: "false", Status: "bogus"},
		{Schema: ThinkingModeSchema, Requested: "false", Status: ollama.ThinkingStatusNotAdvertised, Resolved: "false"},
		{Schema: ThinkingModeSchema, Requested: "false", Status: ollama.ThinkingStatusNotAdvertised, CannotDisable: true},
		{Schema: ThinkingModeSchema, Requested: "false", Status: ollama.ThinkingStatusResolved},
	}
	for i, bad := range badReceipts {
		if err := bad.Validate(); err == nil {
			t.Fatalf("bad receipt %d validated: %+v", i, bad)
		}
	}
}
