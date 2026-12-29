package analysis

import (
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/score"
	"github.com/blisspixel/fitr/internal/stats"
)

func newAnalysisSequentialBase(t *testing.T, profile device.Profile) (*record.Record, stats.SequentialSchedule) {
	t.Helper()
	checks := []eval.CheckSpec{
		{ID: "so_a", Kind: "check", Need: "structured_output", Family: "fa", Origin: "builtin", NumPredict: 16},
		{ID: "so_b", Kind: "check", Need: "structured_output", Family: "fb", Origin: "builtin", NumPredict: 16},
	}
	prov, err := record.NewRunProvenance(
		"sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64), profile, record.SequentialScoringPolicy(),
		record.SoftwareReceipt{FitrVersion: "0.11.38-test", SoftwareBuildSHA256: "sha256:" + strings.Repeat("3", 64), BackendProtocol: record.BackendProtocolOllama},
	)
	if err != nil {
		t.Fatal(err)
	}
	designs, err := record.BuildSequentialNeedDesigns(checks, profile)
	if err != nil {
		t.Fatal(err)
	}
	sched, err := stats.SealSequentialSchedule(stats.SequentialScheduleInput{
		MaxRounds: 30, ProfileDigest: prov.ProfileSHA256, PolicyDigest: prov.ScoringPolicySHA256, Needs: designs, SeedSource: stats.SeedSourceCSPRNG,
	})
	if err != nil {
		t.Fatal(err)
	}
	fp := device.Fingerprint{
		Host: "test-host", OS: "linux", CPU: "cpu", RAMGb: 32, GPU: "gpu", GPUBackend: "vulkan",
		Runtime: "ollama 0.40", InferenceDevice: "GPU 100%", Config: map[string]string{"OLLAMA_FLASH_ATTENTION": "1"}, ConfigSource: device.ConfigSourceServerLog,
	}
	eff := 8192
	fpV2, err := device.NewFingerprintV2(fp, device.ContextVerification{RequestedTokens: 8192, EffectiveTokens: &eff, EffectiveSource: device.ContextSourceRuntimeReport})
	if err != nil {
		t.Fatal(err)
	}
	key, err := fpV2.ComparabilityKey()
	if err != nil {
		t.Fatal(err)
	}
	r := &record.Record{
		SchemaVersion: record.SequentialEvidenceSchemaVersion, Model: "seq-model",
		StartedAt: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Level:     "default", ExecutionPolicy: record.ExecutionDisabled, SeedSet: "2026-12-29T10:00:00Z",
		Repeats: 3, NumCtx: 8192, Device: fp, DeviceV2: &fpV2, DeviceKey: key, Profile: profile.Name,
		Rep: score.RepetitionMetrics(""),
	}
	if err := r.PlanSequential(sched); err != nil {
		t.Fatal(err)
	}
	id, err := record.NewModelIdentity("seq-model", "seq-model", "ollama", "ollama 0.40", "sha256:"+strings.Repeat("9", 64), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AttachManifest(id, prov); err != nil {
		t.Fatal(err)
	}
	return r, sched
}

func completedSequentialAnalysisRecord(t *testing.T) *record.Record {
	t.Helper()
	profile := device.Profile{
		Name:  "default",
		Gates: map[string]device.Gate{"structured_output": {"pass_rate_min": 0.75}},
	}
	r, sched := newAnalysisSequentialBase(t, profile)
	ctrl, err := stats.NewFiltrationController(sched)
	if err != nil {
		t.Fatal(err)
	}
	for {
		entries, round, ok, err := ctrl.NextRound("structured_output")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		var roundObs []stats.SequentialObservation
		for _, e := range entries {
			seed, _ := record.SequentialInstanceSeedUint64(e.InstanceSeed)
			r.Checks = append(r.Checks, eval.CheckOutcome{
				TaskID: e.TaskID, Family: e.Family, Need: e.Need, Origin: "builtin",
				Seed: seed, Pass: true, Outcome: eval.OutcomePass,
			})
			roundObs = append(roundObs, stats.SequentialObservation{
				ScheduleIndex: e.ScheduleIndex, Round: round, Need: e.Need,
				Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: stats.OutcomePass,
			})
		}
		snap, err := ctrl.RecordRound("structured_output", round, roundObs)
		if err != nil {
			t.Fatal(err)
		}
		if snap.Decision != stats.DecisionContinue {
			break
		}
	}
	comp, err := ctrl.Complete()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AttachSequential(sched, comp); err != nil {
		t.Fatal(err)
	}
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

func TestFromRecordAcceptsValidatedSchema7SequentialReceipt(t *testing.T) {
	r := completedSequentialAnalysisRecord(t)
	report, err := FromRecord(r)
	if err != nil {
		t.Fatalf("FromRecord(schema 7): %v", err)
	}
	if report.Source.RecordSchema != record.SequentialEvidenceSchemaVersion ||
		report.Source.ManifestSchema != record.SequentialRunManifestSchema ||
		report.Source.CompletionSchema != record.SequentialCompletionReceiptSchema {
		t.Fatalf("unexpected source envelope: %+v", report.Source)
	}
	if report.Sequential == nil || len(report.Sequential.Needs) != 1 ||
		report.Sequential.Needs[0].Decision != stats.DecisionAboveGate ||
		report.Sequential.Needs[0].Gate != "3/4" {
		t.Fatalf("unexpected sequential analysis projection: %+v", report.Sequential)
	}
	for _, g := range report.Gaps {
		if g.Code == GapCheckRepeatsLow {
			t.Fatalf("sequential run should not emit fixed single-trial gap: %+v", g)
		}
	}
	r.Sequential.Completion.Needs[0].Decision = stats.DecisionBelowGate
	if _, err := FromRecord(r); err == nil {
		t.Fatal("FromRecord accepted tampered schema-7 sequential record")
	}
}
