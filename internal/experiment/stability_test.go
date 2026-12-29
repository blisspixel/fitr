package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
)

func synthDigest(label string) string {
	sum := sha256.Sum256([]byte(label))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func baseStabilityProvenance() ToolStabilityProvenance {
	return ToolStabilityProvenance{
		ArtifactDigest:       synthDigest("artifact:qwen3:8b:q4_k_m"),
		MachineKey:           "host-linux-rtx4090-ctx8192",
		RuntimeProfile:       "ollama-0.12.0-cuda12",
		PromptTemplateSHA256: synthDigest("template:qwen3-tools-v1"),
		SamplingDigest:       synthDigest("sampling:temp=0,seed=42,ctx=8192"),
		SeedSet:              "stability-suite-v1",
		TaskSetSHA256:        synthDigest("tasks:builtin-tools-v1"),
		SpecSHA256:           synthDigest("spec:tool-checks-v1"),
		ScorerSHA256:         synthDigest("scorer:fitr.eval.grade/v1"),
	}
}

func buildSyntheticInstances(count int) []ToolStabilityInstance {
	families := []struct{ need, family string }{
		{"tool_calling", "tool_exact_args"},
		{"tool_calling", "tool_dispatch"},
		{"tool_restraint", "tool_irrelevance"},
		{"tool_restraint", "tool_injection"},
	}
	instances := make([]ToolStabilityInstance, 0, count)
	for i := range count {
		f := families[i%len(families)]
		id := fmt.Sprintf("inst-%03d", i)
		instances = append(instances, ToolStabilityInstance{
			InstanceID:    id,
			TaskID:        fmt.Sprintf("tool-%02d", i%20),
			Family:        f.family,
			Need:          f.need,
			Seed:          uint64(1000 + i),
			RequestSHA256: synthDigest("req:" + id + ":" + f.family),
		})
	}
	return instances
}

func buildStabilityBundle(
	t *testing.T,
	count int,
	outcomeFor func(runIdx, instIdx int) (string, string),
) ToolStabilityBundle {
	t.Helper()
	prov := baseStabilityProvenance()
	instances := buildSyntheticInstances(count)
	runs := make([]ToolStabilityRun, 0, 4)
	for r := range 4 {
		runID := fmt.Sprintf("run-%02d", r+1)
		attempts := make([]ToolStabilityAttempt, 0, count)
		for i, inst := range instances {
			outcome, reqOverride := outcomeFor(r, i)
			if outcome == "" {
				continue // simulate omitted/missing outcome
			}
			reqDigest := inst.RequestSHA256
			if reqOverride == "EMPTY" {
				reqDigest = ""
			} else if reqOverride != "" {
				reqDigest = reqOverride
			}
			attempts = append(attempts, ToolStabilityAttempt{
				InstanceID:    inst.InstanceID,
				TaskID:        inst.TaskID,
				Family:        inst.Family,
				Need:          inst.Need,
				Seed:          inst.Seed,
				RequestSHA256: reqDigest,
				Outcome:       outcome,
			})
		}
		runs = append(runs, ToolStabilityRun{
			RunID:          runID,
			ExecutionNonce: fmt.Sprintf("nonce-%02d", r+1),
			ReceiptSHA256:  synthDigest("receipt:" + runID),
			Provenance:     prov,
			Outcomes:       attempts,
		})
	}
	return ToolStabilityBundle{
		Schema: ToolStabilityBundleSchema,
		Plan: ToolStabilityPlan{
			Provenance:   prov,
			ExpectedRuns: 4,
			Instances:    instances,
		},
		Runs: runs,
	}
}

func TestToolStabilityPersistentFailuresAt90PercentPassRate(t *testing.T) {
	// Fixture 1: persistent 10 failures -> every run passes 90/100, all-run pass = 90/100.
	persistent := buildStabilityBundle(t, 100, func(_, instIdx int) (string, string) {
		if instIdx < 10 {
			return StabilityOutcomeFail, ""
		}
		return StabilityOutcomePass, ""
	})
	repP, err := EvaluateToolStability(persistent)
	if err != nil {
		t.Fatalf("persistent evaluation failed: %v", err)
	}
	if repP.Status != "observed" || repP.AllRunPassCount != 90 || repP.AlwaysPassed != 90 ||
		repP.AlwaysFailed != 10 || repP.Mixed != 0 || repP.Unresolved != 0 {
		t.Fatalf("unexpected persistent summary: %+v", repP)
	}
	if !repP.ObservedOnly || repP.FutureReliabilityClaimed || !repP.DecisionsAndRankingsUntouched {
		t.Fatalf("honesty flags violated: %+v", repP)
	}
	for _, r := range repP.Runs {
		if r.Passed != 90 || r.Failed != 10 || r.Unresolved != 0 {
			t.Fatalf("persistent per-run count mismatch: %+v", r)
		}
	}
}

func TestToolStabilityRotatingFailuresAt90PercentPassRate(t *testing.T) {
	// Fixture 2: rotating 10 failures -> every run passes 90/100, all-run pass = 60/100, mixed = 40.
	rotating := buildStabilityBundle(t, 100, func(runIdx, instIdx int) (string, string) {
		if instIdx >= runIdx*10 && instIdx < (runIdx+1)*10 {
			return StabilityOutcomeFail, ""
		}
		return StabilityOutcomePass, ""
	})
	repR, err := EvaluateToolStability(rotating)
	if err != nil {
		t.Fatalf("rotating evaluation failed: %v", err)
	}
	if repR.Status != "observed" || repR.AllRunPassCount != 60 || repR.AlwaysPassed != 60 ||
		repR.AlwaysFailed != 0 || repR.Mixed != 40 || repR.Unresolved != 0 || len(repR.MixedInstanceIDs) != 40 {
		t.Fatalf("unexpected rotating summary: %+v", repR)
	}
	first := repR.Instances[0]
	if first.Group != StabilityMixed || !reflect.DeepEqual(first.FailedRunIDs, []string{"run-01"}) ||
		!reflect.DeepEqual(first.ChangedRunIDs, []string{"run-02", "run-03", "run-04"}) {
		t.Fatalf("unexpected mixed row for inst-000: %+v", first)
	}
	fifteen := repR.Instances[15]
	if fifteen.Group != StabilityMixed || !reflect.DeepEqual(fifteen.FailedRunIDs, []string{"run-02"}) ||
		!reflect.DeepEqual(fifteen.ChangedRunIDs, []string{"run-02"}) {
		t.Fatalf("unexpected mixed row for inst-015: %+v", fifteen)
	}
}

func TestToolStabilityAllPassAllFailAndReorderedRunsInvariance(t *testing.T) {
	// Fixture 3: all-pass control.
	allPass := buildStabilityBundle(t, 16, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
	repPass, err := EvaluateToolStability(allPass)
	if err != nil || repPass.AlwaysPassed != 16 || repPass.AlwaysFailed != 0 || repPass.Mixed != 0 || len(repPass.Families) != 4 {
		t.Fatalf("all-pass control mismatch: %+v err=%v", repPass, err)
	}

	// Fixture 4: all-fail control.
	allFail := buildStabilityBundle(t, 16, func(_, _ int) (string, string) { return StabilityOutcomeFail, "" })
	repFail, err := EvaluateToolStability(allFail)
	if err != nil || repFail.AlwaysPassed != 0 || repFail.AlwaysFailed != 16 || repFail.Mixed != 0 {
		t.Fatalf("all-fail control mismatch: %+v err=%v", repFail, err)
	}

	// Fixture 5: reordered runs produce an identical report byte-for-byte.
	ordered := buildStabilityBundle(t, 20, func(runIdx, instIdx int) (string, string) {
		if (runIdx+instIdx)%5 == 0 {
			return StabilityOutcomeFail, ""
		}
		return StabilityOutcomePass, ""
	})
	repA, err := EvaluateToolStability(ordered)
	if err != nil {
		t.Fatalf("ordered eval failed: %v", err)
	}
	reordered := ordered
	reordered.Runs = []ToolStabilityRun{ordered.Runs[3], ordered.Runs[1], ordered.Runs[0], ordered.Runs[2]}
	repB, err := EvaluateToolStability(reordered)
	if err != nil {
		t.Fatalf("reordered eval failed: %v", err)
	}
	if !reflect.DeepEqual(repA, repB) {
		t.Fatalf("reordering runs changed classification:\nA=%+v\nB=%+v", repA, repB)
	}
}

func TestToolStabilityRejectsDuplicateReceiptsAndIncompatibleJoins(t *testing.T) {
	// Fixtures 6-8: duplicate run_id, copied receipt_sha256, duplicate execution_nonce.
	t.Run("duplicate run_id", func(t *testing.T) {
		b := buildStabilityBundle(t, 8, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
		b.Runs[2].RunID = b.Runs[0].RunID
		assertStabilityErrorContains(t, b, "duplicate receipt")
	})
	t.Run("copied receipt_sha256", func(t *testing.T) {
		b := buildStabilityBundle(t, 8, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
		b.Runs[2].ReceiptSHA256 = b.Runs[0].ReceiptSHA256
		assertStabilityErrorContains(t, b, "duplicate receipt")
	})
	t.Run("duplicate execution_nonce", func(t *testing.T) {
		b := buildStabilityBundle(t, 8, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
		b.Runs[3].ExecutionNonce = b.Runs[1].ExecutionNonce
		assertStabilityErrorContains(t, b, "duplicate receipt")
	})

	// Fixtures 14-17 & 19: template, sampling, artifact, machine, runtime, seedset, scorer, request digest mismatches.
	mismatches := []struct {
		name   string
		mutate func(*ToolStabilityBundle)
		want   string
	}{
		{"template mismatch", func(b *ToolStabilityBundle) {
			b.Runs[1].Provenance.PromptTemplateSHA256 = synthDigest("other-template")
		}, "prompt_template_sha256"},
		{"sampling mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.SamplingDigest = synthDigest("temp=0.7") }, "sampling_digest"},
		{"artifact mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.ArtifactDigest = synthDigest("other-artifact") }, "artifact_digest"},
		{"machine mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.MachineKey = "other-host" }, "machine_key"},
		{"runtime mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.RuntimeProfile = "llama-server-b9999" }, "runtime_profile"},
		{"seedset mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.SeedSet = "different-seedset" }, "seedset"},
		{"scorer mismatch", func(b *ToolStabilityBundle) { b.Runs[1].Provenance.ScorerSHA256 = synthDigest("scorer:v2") }, "scorer_sha256"},
		{"attempt request digest mismatch", func(b *ToolStabilityBundle) { b.Runs[2].Outcomes[0].RequestSHA256 = synthDigest("tampered-req") }, "request_sha256"},
		{"undeclared instance", func(b *ToolStabilityBundle) { b.Runs[0].Outcomes[0].InstanceID = "inst-unknown" }, "undeclared instance"},
		{"unknown outcome token", func(b *ToolStabilityBundle) { b.Runs[0].Outcomes[0].Outcome = "maybe" }, "unsupported outcome"},
	}
	for _, tc := range mismatches {
		t.Run(tc.name, func(t *testing.T) {
			b := buildStabilityBundle(t, 8, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
			tc.mutate(&b)
			assertStabilityErrorContains(t, b, tc.want)
		})
	}
}

func assertStabilityErrorContains(t *testing.T, bundle ToolStabilityBundle, want string) {
	t.Helper()
	_, err := EvaluateToolStability(bundle)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %v", want, err)
	}
}

func TestToolStabilityPreservesNonScorableOutcomesAndEvidenceGateAsUnresolved(t *testing.T) {
	// Fixtures 9-12 & 18: missing, cancelled, refused, infrastructure error, and missing pass request_sha256
	// must NEVER be counted as model failures.
	bundle := buildStabilityBundle(t, 8, func(runIdx, instIdx int) (string, string) {
		if runIdx == 2 {
			switch instIdx {
			case 0:
				return "", "" // omitted -> missing
			case 1:
				return StabilityOutcomeCancelled, ""
			case 2:
				return StabilityOutcomeRefused, ""
			case 3:
				return StabilityOutcomeError, ""
			case 4:
				return StabilityOutcomePass, "EMPTY" // missing request digest on pass -> unresolved
			}
		}
		return StabilityOutcomePass, ""
	})
	rep, err := EvaluateToolStability(bundle)
	if err != nil {
		t.Fatalf("non-scorable eval failed: %v", err)
	}
	if rep.Status != StabilityUnresolved || rep.Unresolved != 5 || rep.AlwaysPassed != 3 || rep.AlwaysFailed != 0 || rep.Mixed != 0 {
		t.Fatalf("non-scorable outcomes misclassified: %+v", rep)
	}
	if rep.Runs[2].Failed != 0 || rep.Runs[2].Unresolved != 5 {
		t.Fatalf("unknown/error outcomes counted as failure: %+v", rep.Runs[2])
	}
	wantReasons := map[int]string{
		0: "missing outcome in run",
		1: "cancelled",
		2: "refused",
		3: "error",
		4: "missing request_sha256",
	}
	for idx, substr := range wantReasons {
		got := rep.Instances[idx].UnresolvedReasons["run-03"]
		if rep.Instances[idx].Group != StabilityUnresolved || !strings.Contains(got, substr) {
			t.Fatalf("instance %d unresolved reason = %q, want %q", idx, got, substr)
		}
	}

	// Fixture 13: contaminated run forces every instance unresolved explicitly.
	contam := buildStabilityBundle(t, 4, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
	contam.Runs[1].Contamination = []string{"other-model:7b"}
	repC, err := EvaluateToolStability(contam)
	if err != nil {
		t.Fatalf("contaminated eval failed: %v", err)
	}
	if repC.Status != StabilityUnresolved || repC.Unresolved != 4 || repC.AlwaysPassed != 0 || !repC.Runs[1].Contaminated {
		t.Fatalf("contaminated run not preserved explicitly: %+v", repC)
	}
}

func TestLoadToolStabilityBundleRejectsUnknownFieldsAndRoundTrips(t *testing.T) {
	bundle := buildStabilityBundle(t, 4, func(_, _ int) (string, string) { return StabilityOutcomePass, "" })
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadToolStabilityBundle(raw)
	if err != nil || !reflect.DeepEqual(loaded, bundle) {
		t.Fatalf("bundle roundtrip failed: err=%v", err)
	}
	badJSON := `{"schema":"fitr.experiment.tool-stability.v1","unexpected":true}`
	if _, err := LoadToolStabilityBundle([]byte(badJSON)); err == nil {
		t.Fatal("expected strict JSON decode to reject unknown field")
	}
}

func TestEvaluateRecordStabilityEnforcesEvidenceGateAndRejectsDuplicates(t *testing.T) {
	// Fixture 20: current sealed fitr records stop honestly at the evidence gate.
	r1 := makeSealedSavedRecord(t, "run-saved-01", "shared-seed")
	r2 := makeSealedSavedRecord(t, "run-saved-02", "shared-seed")

	rep, err := EvaluateRecordStability([]*record.Record{r1, r2})
	if err != nil {
		t.Fatalf("saved-record stability gate returned unexpected error: %v", err)
	}
	if rep.Status != StabilityUnresolved || rep.RunCount != 2 || !rep.ObservedOnly || rep.FutureReliabilityClaimed {
		t.Fatalf("unexpected saved-record report: %+v", rep)
	}
	joined := strings.Join(rep.UnresolvedReasons, "; ")
	for _, want := range []string{"input/request digest", "without tool definitions", "rendered request and sampling", "distinct run_id"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing evidence-gate reason %q in %q", want, joined)
		}
	}

	// Duplicate saved run ID rejected.
	if _, err := EvaluateRecordStability([]*record.Record{r1, r1}); err == nil || !strings.Contains(err.Error(), "duplicate receipt") {
		t.Fatalf("expected duplicate receipt error, got %v", err)
	}
	// Mismatched seedset rejected.
	r3 := makeSealedSavedRecord(t, "run-saved-03", "other-seed")
	if _, err := EvaluateRecordStability([]*record.Record{r1, r3}); err == nil || !strings.Contains(err.Error(), "seedset mismatch") {
		t.Fatalf("expected seedset mismatch error, got %v", err)
	}
}

func makeSealedSavedRecord(t *testing.T, runID, seedSet string) *record.Record {
	t.Helper()
	// Distinct StartedAt ensures distinct derived RunIDs across saved runs.
	started := "2026-12-28T00:00:00Z"
	if strings.HasSuffix(runID, "02") {
		started = "2026-12-28T00:05:00Z"
	} else if strings.HasSuffix(runID, "03") {
		started = "2026-12-28T00:10:00Z"
	}
	return sealedExperimentRecordWithSeed(t, 8192, nil, started, synthDigest("model:qwen3:8b"), "Q4_K_M", 30.0, seedSet)
}
