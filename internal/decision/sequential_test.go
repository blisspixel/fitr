package decision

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

func newDecisionSequentialBase(t *testing.T, profile device.Profile, checks []eval.CheckSpec, maxRounds int) (*record.Record, stats.SequentialSchedule) {
	t.Helper()
	prov, err := record.NewRunProvenance(
		"sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64),
		profile, record.SequentialScoringPolicy(),
		record.SoftwareReceipt{
			FitrVersion: "0.11.38-test", SoftwareBuildSHA256: "sha256:" + strings.Repeat("3", 64),
			BackendProtocol: record.BackendProtocolOllama,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	designs, err := record.BuildSequentialNeedDesigns(checks, profile)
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
	fp := device.Fingerprint{
		Host: "test-host", OS: "linux", CPU: "cpu", RAMGb: 32, GPU: "gpu", GPUBackend: "vulkan",
		Runtime: "ollama 0.40", InferenceDevice: "GPU 100%",
		Config: map[string]string{"OLLAMA_FLASH_ATTENTION": "1"}, ConfigSource: device.ConfigSourceServerLog,
	}
	eff := 8192
	fpV2, err := device.NewFingerprintV2(fp, device.ContextVerification{
		RequestedTokens: 8192, EffectiveTokens: &eff, EffectiveSource: device.ContextSourceRuntimeReport,
	})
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

func buildDecisionSequentialRecord(t *testing.T, checks []eval.CheckSpec, maxRounds int, outcomeFn func(stats.ScheduledEntry) eval.Outcome) *record.Record {
	t.Helper()
	profile := device.Profile{
		Name:  "default",
		Gates: map[string]device.Gate{"structured_output": {"pass_rate_min": 0.75}},
	}
	r, sched := newDecisionSequentialBase(t, profile, checks, maxRounds)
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
			out := outcomeFn(e)
			seed, _ := record.SequentialInstanceSeedUint64(e.InstanceSeed)
			trial, _ := record.EvalOutcomeToTrialOutcome(out)
			r.Checks = append(r.Checks, eval.CheckOutcome{
				TaskID: e.TaskID, Family: e.Family, Need: e.Need, Origin: "builtin",
				Seed: seed, Pass: out == eval.OutcomePass, Outcome: out,
			})
			roundObs = append(roundObs, stats.SequentialObservation{
				ScheduleIndex: e.ScheduleIndex, Round: round, Need: e.Need,
				Family: e.Family, TaskID: e.TaskID, InstanceSeed: e.InstanceSeed, Outcome: trial,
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

func TestDecisionEvaluateSequentialNeverUsesFixedWilson(t *testing.T) {
	twoFam := []eval.CheckSpec{
		{ID: "so_a", Kind: "check", Need: "structured_output", Family: "fa", Origin: "builtin", NumPredict: 16},
		{ID: "so_b", Kind: "check", Need: "structured_output", Family: "fb", Origin: "builtin", NumPredict: 16},
	}
	rAbove := buildDecisionSequentialRecord(t, twoFam, 40, func(stats.ScheduledEntry) eval.Outcome { return eval.OutcomePass })
	rBelow := buildDecisionSequentialRecord(t, twoFam, 20, func(stats.ScheduledEntry) eval.Outcome { return eval.OutcomeFail })
	rGuard := buildDecisionSequentialRecord(t, twoFam, 40, func(e stats.ScheduledEntry) eval.Outcome {
		if e.Family == "fb" {
			return eval.OutcomeFail
		}
		return eval.OutcomePass
	})
	oneFam := []eval.CheckSpec{{ID: "so_only", Kind: "check", Need: "structured_output", Family: "only", Origin: "builtin", NumPredict: 16}}
	rSingle := buildDecisionSequentialRecord(t, oneFam, 40, func(stats.ScheduledEntry) eval.Outcome { return eval.OutcomePass })

	rateSpec := func(minRate float64) DecisionSpec {
		r := minRate
		return DecisionSpec{
			Schema: SpecSchema, Name: "seq-test", Evidence: EvidenceScreen,
			Requirements: []Requirement{{ID: "so", Behavior: &BehaviorRequirement{Need: "structured_output", MinimumRate: &r}}},
		}
	}

	ev, err := Evaluate(rAbove, rateSpec(0.75))
	if err != nil || ev.State != DecisionEligible || ev.Requirements[0].IntervalLow != nil {
		t.Fatalf("ABOVE_GATE @ 0.75 = (%+v, %v), expected eligible with no Wilson interval", ev, err)
	}
	evHigher, err := Evaluate(rAbove, rateSpec(0.80))
	if err != nil || evHigher.State != DecisionUnresolved {
		t.Fatalf("ABOVE_GATE @ 0.80 must stay unresolved: (%+v, %v)", evHigher, err)
	}
	evBelow, err := Evaluate(rBelow, rateSpec(0.75))
	if err != nil || evBelow.State != DecisionIneligible {
		t.Fatalf("BELOW_GATE @ 0.75 must be disproven: (%+v, %v)", evBelow, err)
	}
	evLower, err := Evaluate(rBelow, rateSpec(0.60))
	if err != nil || evLower.State != DecisionUnresolved {
		t.Fatalf("BELOW_GATE @ 0.60 must stay unresolved: (%+v, %v)", evLower, err)
	}
	evGuard, err := Evaluate(rGuard, rateSpec(0.75))
	if err != nil || evGuard.State != DecisionUnresolved {
		t.Fatalf("family-guard stop must stay unresolved: (%+v, %v)", evGuard, err)
	}
	evSingle, err := Evaluate(rSingle, rateSpec(0.75))
	if err != nil || evSingle.State != DecisionUnresolved {
		t.Fatalf("single-family sequential run must stay unresolved: (%+v, %v)", evSingle, err)
	}
}
