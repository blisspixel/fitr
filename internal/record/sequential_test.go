package record

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/stats"
)

func testSequentialChecks() []eval.CheckSpec {
	return []eval.CheckSpec{
		{ID: "so_a1", Kind: "check", Need: "structured_output", Family: "so_a", Origin: "builtin", NumPredict: 32},
		{ID: "so_a2", Kind: "check", Need: "structured_output", Family: "so_a", Origin: "builtin", NumPredict: 32},
		{ID: "so_b1", Kind: "check", Need: "structured_output", Family: "so_b", Origin: "builtin", NumPredict: 32},
		{ID: "ip_a1", Kind: "check", Need: "instruction_precision", Family: "ip_a", Origin: "builtin", NumPredict: 32},
		{ID: "ip_b1", Kind: "check", Need: "instruction_precision", Family: "ip_b", Origin: "builtin", NumPredict: 32},
	}
}

func testSequentialProfile() device.Profile {
	return device.Profile{
		Name: "default",
		Gates: map[string]device.Gate{
			"structured_output":     {"pass_rate_min": 0.75},
			"instruction_precision": {"pass_rate_min": 0.70},
		},
	}
}

func newTestSequentialRecordBase(t *testing.T, profile device.Profile, maxRounds int) (*Record, stats.SequentialSchedule, RunProvenance) {
	t.Helper()
	prov, err := NewRunProvenance(testDigest("1"), testDigest("2"), profile, SequentialScoringPolicy(), SoftwareReceipt{
		FitrVersion: "0.11.38-test", SoftwareBuildSHA256: testDigest("3"), BackendProtocol: BackendProtocolOllama,
	})
	if err != nil {
		t.Fatal(err)
	}
	designs, err := BuildSequentialNeedDesigns(testSequentialChecks(), profile)
	if err != nil {
		t.Fatal(err)
	}
	sched, err := stats.SealSequentialSchedule(stats.SequentialScheduleInput{
		MaxRounds: maxRounds, ProfileDigest: prov.ProfileSHA256, PolicyDigest: prov.ScoringPolicySHA256,
		Needs: designs, SeedSource: stats.SeedSourceCSPRNG,
	})
	if err != nil {
		t.Fatal(err)
	}
	fp := testSequentialFingerprint()
	effective := 8192
	fpV2, err := device.NewFingerprintV2(fp, device.ContextVerification{
		RequestedTokens: 8192, EffectiveTokens: &effective, EffectiveSource: device.ContextSourceRuntimeReport,
	})
	if err != nil {
		t.Fatal(err)
	}
	key, err := fpV2.ComparabilityKey()
	if err != nil {
		t.Fatal(err)
	}
	r := &Record{
		SchemaVersion: SequentialEvidenceSchemaVersion, Model: "seq-model:8b",
		StartedAt:       time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Level:           "default",
		ExecutionPolicy: ExecutionDisabled,
		SeedSet:         "2026-12-29T10:00:00Z",
		Repeats:         3, NumCtx: 8192, Device: fp, DeviceV2: &fpV2, DeviceKey: key, Profile: profile.Name,
		Rep: score.RepetitionMetrics(""),
	}
	return r, sched, prov
}

func buildCompletedSequentialRecord(t *testing.T, maxRounds int, outcomeFn func(stats.ScheduledEntry) eval.Outcome) *Record {
	t.Helper()
	profile := testSequentialProfile()
	r, sched, prov := newTestSequentialRecordBase(t, profile, maxRounds)
	if err := r.PlanSequential(sched); err != nil {
		t.Fatal(err)
	}
	id, err := NewModelIdentity("seq-model:8b", "seq-model:8b", "ollama", "ollama 0.40", testDigest("9"), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AttachManifest(id, prov); err != nil {
		t.Fatal(err)
	}
	executeSequentialIntoRecord(t, r, sched, outcomeFn)
	counts, err := r.DeriveEvidenceCounts()
	if err != nil {
		t.Fatal(err)
	}
	r.EvidenceCounts = counts
	r.Scorecard = score.ScoreSequential(r.Measured(), r.Sequential.Schedule, r.Sequential.Completion, profile)
	if err := r.CompleteEvidence(profile); err != nil {
		t.Fatal(err)
	}
	return r
}

func testSequentialFingerprint() device.Fingerprint {
	return device.Fingerprint{
		Host: "test-host", OS: "linux", CPU: "test-cpu", RAMGb: 64, GPU: "test-gpu",
		GPUBackend: "vulkan", Runtime: "ollama 0.40", InferenceDevice: "GPU 100%",
		Config:       map[string]string{"OLLAMA_FLASH_ATTENTION": "1"},
		ConfigSource: device.ConfigSourceServerLog,
	}
}

func executeSequentialIntoRecord(t *testing.T, r *Record, sched stats.SequentialSchedule, outcomeFn func(stats.ScheduledEntry) eval.Outcome) {
	t.Helper()
	ctrl, err := stats.NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range sched.Needs {
		for {
			entries, round, ok, err := ctrl.NextRound(d.Need)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			roundObs := make([]stats.SequentialObservation, 0, len(entries))
			for _, e := range entries {
				out := outcomeFn(e)
				seed, err := SequentialInstanceSeedUint64(e.InstanceSeed)
				if err != nil {
					t.Fatal(err)
				}
				trial, err := EvalOutcomeToTrialOutcome(out)
				if err != nil {
					t.Fatal(err)
				}
				r.Checks = append(r.Checks, eval.CheckOutcome{
					TaskID: e.TaskID, Family: e.Family, Need: e.Need, Origin: "builtin",
					Seed: seed, Pass: out == eval.OutcomePass, Outcome: out,
				})
				roundObs = append(roundObs, stats.SequentialObservation{
					ScheduleIndex: e.ScheduleIndex, Round: e.Round, Need: e.Need,
					Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: trial,
				})
			}
			snap, err := ctrl.RecordRound(d.Need, round, roundObs)
			if err != nil {
				t.Fatal(err)
			}
			if snap.Decision != stats.DecisionContinue {
				break
			}
		}
	}
	comp, err := ctrl.Complete()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AttachSequential(sched, comp); err != nil {
		t.Fatal(err)
	}
}

func testDigest(ch string) string { return "sha256:" + strings.Repeat(ch, 64) }

func TestSchema7SequentialLifecycleSaveAndDecode(t *testing.T) {
	r := buildCompletedSequentialRecord(t, 40, func(stats.ScheduledEntry) eval.Outcome {
		return eval.OutcomePass
	})
	if r.SchemaVersion != SequentialEvidenceSchemaVersion {
		t.Fatalf("schema = %d, want 7", r.SchemaVersion)
	}
	if r.Manifest.Schema != SequentialRunManifestSchema || r.Completion.Schema != SequentialCompletionReceiptSchema {
		t.Fatalf("schemas = (%q, %q)", r.Manifest.Schema, r.Completion.Schema)
	}
	if issue := r.EvidenceIntegrityIssue(); issue != "" {
		t.Fatalf("EvidenceIntegrityIssue = %q", issue)
	}
	if r.Scorecard.Needs["structured_output"].State != score.Pass || r.Scorecard.Needs["instruction_precision"].State != score.Pass {
		t.Fatalf("expected PASS on both sequential needs: %+v", r.Scorecard.Needs)
	}
	if len(r.Checks) >= r.TaskPlan.CheckTrialsLimit {
		t.Fatalf("expected early stopping before max rounds: executed=%d limit=%d", len(r.Checks), r.TaskPlan.CheckTrialsLimit)
	}

	store := NewStore(t.TempDir())
	paths, err := store.Save(r)
	if err != nil {
		t.Fatalf("Store.Save: %v", err)
	}
	loaded, err := store.Read(paths.CanonicalPath)
	if err != nil {
		t.Fatalf("Store.Read: %v", err)
	}
	if !loaded.IsSequentialEvidence() || loaded.EvidenceIntegrityIssue() != "" {
		t.Fatalf("reloaded sequential record invalid: issue=%q", loaded.EvidenceIntegrityIssue())
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeSequentialRecordJSON(raw)
	if err != nil {
		t.Fatalf("DecodeSequentialRecordJSON: %v", err)
	}
	if decoded.Sequential.Schedule.CommitmentSHA256 != r.Sequential.Schedule.CommitmentSHA256 {
		t.Fatal("decoded schedule commitment mismatch")
	}
}

func TestSchema7SequentialRejectsTamperingAndContractViolations(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Record)
		want   string
	}{
		{
			name:   "tampered check outcome",
			mutate: func(r *Record) { r.Checks[0].Outcome = eval.OutcomeFail; r.Checks[0].Pass = false },
			want:   "does not match completion observation",
		},
		{
			name:   "tampered check seed",
			mutate: func(r *Record) { r.Checks[0].Seed++ },
			want:   "does not match completion observation",
		},
		{
			name:   "tampered sequential decision",
			mutate: func(r *Record) { r.Sequential.Completion.Needs[0].Decision = stats.DecisionInconclusive },
			want:   "sequential replay verification failed",
		},
		{
			name:   "missing sequential payload",
			mutate: func(r *Record) { r.Sequential = nil },
			want:   "missing sequential schedule",
		},
		{
			name:   "legacy adaptive flag on schema 7",
			mutate: func(r *Record) { r.TaskPlan.AdaptiveChecks = true },
			want:   "differs from its manifest",
		},
		{
			name: "tampered schedule commitment",
			mutate: func(r *Record) {
				r.Sequential.Schedule.CommitmentSHA256 = strings.Repeat("0", 64)
			},
			want: "sequential replay verification failed",
		},
		{
			name:   "fixed check digest on schema 7",
			mutate: func(r *Record) { r.TaskPlan.CheckPlanSHA256 = testDigest("a") },
			want:   "cannot carry a fixed check-plan digest",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := buildCompletedSequentialRecord(t, 30, func(stats.ScheduledEntry) eval.Outcome {
				return eval.OutcomePass
			})
			tc.mutate(r)
			if err := r.ValidateEvidenceContract(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateEvidenceContract() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSequentialHelpersRejectInvalidInputs(t *testing.T) {
	if _, err := BuildSequentialNeedDesigns(testSequentialChecks(), device.Profile{Name: "empty"}); err == nil {
		t.Fatal("accepted profile with no gated needs")
	}
	badProfile := device.Profile{Name: "bad", Gates: map[string]device.Gate{"structured_output": {"pass_rate_min": 1.0}}}
	if _, err := BuildSequentialNeedDesigns(testSequentialChecks(), badProfile); err == nil {
		t.Fatal("accepted gate == 1.0")
	}
	if _, err := SequentialInstanceSeedUint64("not-hex"); err == nil {
		t.Fatal("accepted non-hex instance seed")
	}
	if _, err := EvalOutcomeToTrialOutcome(eval.Outcome("bogus")); err == nil {
		t.Fatal("accepted bogus eval outcome")
	}
	r6 := &Record{SchemaVersion: EvidenceSchemaVersion, Sequential: &SequentialEvidence{}}
	if err := r6.ValidateEvidenceContract(); err == nil || !strings.Contains(err.Error(), "schema 7") {
		t.Fatalf("schema 6 with sequential evidence err = %v", err)
	}
	if _, err := DecodeSequentialRecordJSON([]byte(`{"schema_version":6}`)); err == nil {
		t.Fatal("DecodeSequentialRecordJSON accepted schema 6")
	}
}
