package automation

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/autoruntime"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/role"
	"github.com/blisspixel/fitr/internal/stats"
)

func TestAssessExplorationCurtailment48At075Floor(t *testing.T) {
	// With 48 planned observations and a 0.75 floor (#184):
	// 6 failures (42/48 best case) still has Wilson Lo >= 0.75.
	sixFail, err := AssessExplorationCurtailment("exploration", 0, 6, 48, 0.75)
	if err != nil {
		t.Fatal(err)
	}
	if !sixFail.CanQualify || sixFail.TerminalReason != "" {
		t.Fatalf("expected 6 failures of 48 to remain feasible, got %+v", sixFail)
	}

	// 7 failures (41/48 best case) drops plain-Wilson Lo below 0.75 -> curtailed.
	sevenFail, err := AssessExplorationCurtailment("exploration", 0, 7, 48, 0.75)
	if err != nil {
		t.Fatal(err)
	}
	if sevenFail.CanQualify || sevenFail.TerminalReason != CurtailmentTerminalReason || sevenFail.UnrunStatus != UnrunCurtailedStatus {
		t.Fatalf("expected 7 failures of 48 to curtail cleanly, got %+v", sevenFail)
	}
	// Verify every clustered completion also stays below 0.75.
	clustered := stats.ClusteredWilson([]stats.Cluster{{Passes: 0, N: 7}, {Passes: 41, N: 41}})
	if clustered.Lo > sevenFail.OptimisticWilsonLo+1e-12 || clustered.Lo >= 0.75 {
		t.Fatalf("clustered lower bound %.6f must stay <= plain-Wilson ceiling %.6f < 0.75", clustered.Lo, sevenFail.OptimisticWilsonLo)
	}
}

func TestAssessExplorationCurtailmentRejectsConfirmationAndInvalid(t *testing.T) {
	if _, err := AssessExplorationCurtailment("confirmation", 0, 7, 48, 0.75); err == nil {
		t.Fatal("confirmation phase must never be curtailed")
	}
	if _, err := AssessExplorationCurtailment("exploration", 5, 4, 48, 0.75); err == nil {
		t.Fatal("observedPasses > observedTotal must fail")
	}
	if _, err := AssessExplorationCurtailment("exploration", 0, 1, 48, math.NaN()); err == nil {
		t.Fatal("NaN requiredMinRate must fail")
	}
	if _, err := AssessExplorationCurtailment("exploration", 0, 1, 48, 0); err == nil {
		t.Fatal("zero requiredMinRate must fail")
	}
}

func TestCurtailmentNeedsAnUnfinishedExploration(t *testing.T) {
	for _, n := range []int{0, 48} {
		if a, err := AssessExplorationCurtailment("exploration", 0, n, 48, 0.99); err == nil && a.TerminalReason != "" {
			t.Errorf("curtailed at %d observations without an active partial battery", n)
		}
	}
}

func makeThreeCandidateCurtailPlan(t *testing.T) Plan {
	t.Helper()
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	spec := feasibleRole()
	revision, _ := spec.Digest()
	dir := t.TempDir()
	plan := Plan{
		ID: id, Mode: "establish", Adoption: "manual", Spec: spec, RoleRevision: revision,
		LifecycleSHA256: sessionHash("lifecycle"),
		Runtime: autoruntime.Spec{
			Schema: autoruntime.SpecSchema, Executable: dir + "/ollama", ModelStore: dir + "/models",
			ExecutableSHA256: sessionHash("runtime"), LibrariesSHA256: sessionHash("libraries"),
			RuntimeVersion: "0.17.0", NumCtx: 4096, KVCacheType: "f16",
		},
		SoftwareSHA256: sessionHash("software"), TaskSetSHA256: sessionHash("tasks"),
		SpecSHA256: sessionHash("spec"), Profile: "test-profile", DeviceSHA256: sessionHash("device"),
		Repeats: 3, SeedSet: "auto-exploration", EnvelopeSHA256: sessionHash("envelope"),
		PointRequests: 4, PointRequestedOutputTokens: 40,
		Limits: Limits{MaxRequests: 24, MaxRequestedOutputTokens: 240, MaxPoints: 6, WallSeconds: 3600, ConfirmationWallSeconds: 1200},
	}
	plan.Provenance = record.RunProvenance{
		TaskSetSHA256: plan.TaskSetSHA256, SpecSHA256: plan.SpecSHA256,
		ProfileSHA256: sessionHash("profile"), ScoringPolicySHA256: sessionHash("scoring"),
		FitrVersion: "test", SoftwareBuildSHA256: plan.SoftwareSHA256, BackendProtocol: record.BackendProtocolOllama,
	}
	for _, name := range []string{"first", "second", "third"} {
		plan.Candidates = append(plan.Candidates, Candidate{
			ID: name, Model: name + ":latest", ArtifactDigest: sessionHash(name),
			ModelConfigurationSHA256: sessionHash(name + "-configuration"),
		})
	}
	if err := plan.Seal(sessionTime()); err != nil {
		t.Fatal(err)
	}
	return plan
}

func makeSurvivorConfirmation(t *testing.T, plan Plan, survivors []int, journal Journal) role.ConfirmationPlan {
	t.Helper()
	cp := syntheticConfirmation(t, plan)
	all := cp.Candidates
	filtered := make([]role.ConfirmationCandidate, 0, len(survivors))
	for _, pt := range survivors {
		cand := all[pt-1]
		for _, ev := range journal.Events {
			if ev.Action == "point_completed" && ev.Phase == "exploration" && ev.Point == pt {
				cand.RunID, cand.EvidenceSHA256 = ev.RunID, ev.EvidenceSHA256
			}
		}
		filtered = append(filtered, cand)
	}
	cp.Candidates = filtered
	cp.ChosenEvidenceSHA256 = filtered[0].EvidenceSHA256
	resealConfirmation(t, &cp)
	return cp
}

func TestSessionCurtailPointExcludesCandidateAndAllowsSurvivorConfirmation(t *testing.T) {
	plan := makeThreeCandidateCurtailPlan(t)
	receipt, err := NewCurtailmentReceipt(plan.Spec, plan.Spec.Decision.Requirements[0].ID, 0, 20, 48)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCurtailmentReceipt(plan.Spec, plan.Spec.Decision.Requirements[0].ID, 0, 6, 48); err == nil {
		t.Fatal("feasible 6/48 should refuse curtailment receipt")
	}

	store := Store{Results: t.TempDir()}
	sess, err := store.Create(plan)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	clock := sessionTime()
	sess.now = func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}

	// Point 1 (first:latest) starts, reserves a request, then curtails cleanly.
	if err := sess.Append(Event{Action: "point_started", Phase: "exploration", Point: 1, RunID: "exploration-run-1"}, sess.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Reserve(context.Background(), ollama.InferenceRequest{Model: "first:latest", Kind: "generate", MaxOutputTokens: 10}); err != nil {
		t.Fatal(err)
	}
	if err := sess.CurtailPoint(receipt, sess.now()); err != nil {
		t.Fatalf("CurtailPoint failed: %v", err)
	}

	// Points 2 and 3 complete normally; exploration closes.
	for _, ev := range append(sessionPointEvents("exploration", 2), sessionPointEvents("exploration", 3)...) {
		if err := sess.Append(ev, sess.now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := sess.Append(Event{Action: "exploration_closed", StoreRef: sessionStoreRef("exploration")}, sess.now()); err != nil {
		t.Fatal(err)
	}

	// Surviving candidates (points 2 and 3) enter confirmation and Reserve binds second:latest cleanly.
	snap, _, err := sess.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	cp := makeSurvivorConfirmation(t, plan, []int{2, 3}, snap)
	if err := sess.Append(Event{Action: "confirmation_started", Confirmation: &cp}, sess.now()); err != nil {
		t.Fatal(err)
	}
	if err := sess.Append(Event{Action: "point_started", Phase: "confirmation", Point: 1, RunID: "confirmation-run-1"}, sess.now()); err != nil {
		t.Fatal(err)
	}
	order := cp.ExecutionOrder()
	expectedSlot1 := cp.Candidates[order[0]-1].Model.Resolved
	if _, err := sess.Reserve(context.Background(), ollama.InferenceRequest{Model: expectedSlot1, Kind: "generate", MaxOutputTokens: 10}); err != nil {
		t.Fatalf("Reserve on surviving confirmation slot 1 (%s) failed: %v", expectedSlot1, err)
	}
	if _, err := sess.Reserve(context.Background(), ollama.InferenceRequest{Model: "first:latest", Kind: "generate", MaxOutputTokens: 10}); err == nil {
		t.Fatal("curtailed candidate must never match confirmation reservation")
	}
}

func TestCurtailmentReceiptAndJournalTamperRejections(t *testing.T) {
	j := Journal{Schema: JournalSchema, Plan: sessionPlan(t)}
	receipt, err := NewCurtailmentReceipt(j.Plan.Spec, j.Plan.Spec.Decision.Requirements[0].ID, 0, 20, 48)
	if err != nil {
		t.Fatal(err)
	}
	// If all candidates curtail, exploration_closed succeeds with nil StoreRef and finish("no_qualified") works,
	// whereas confirmation_started is refused (<2 survivors).
	j.Events = []Event{
		{Action: "point_started", Phase: "exploration", Point: 1, RunID: "exploration-curtail-1"},
		{Action: "request_reserved", Phase: "exploration", Point: 1, RunID: "exploration-curtail-1", Kind: "generate", RequestedOutputTokens: 10},
		{Action: "point_curtailed", Phase: "exploration", Point: 1, RunID: "exploration-curtail-1", Curtailment: &receipt},
		{Action: "point_started", Phase: "exploration", Point: 2, RunID: "exploration-curtail-2"},
		{Action: "request_reserved", Phase: "exploration", Point: 2, RunID: "exploration-curtail-2", Kind: "generate", RequestedOutputTokens: 10},
		{Action: "point_curtailed", Phase: "exploration", Point: 2, RunID: "exploration-curtail-2", Curtailment: &receipt},
		{Action: "exploration_closed"},
		{Action: "finished", Outcome: "no_qualified"},
	}
	resealJournal(t, &j)
	st, err := j.Replay()
	if err != nil || len(st.CurtailedExploration) != 2 || st.Outcome != "no_qualified" {
		t.Fatalf("all-curtailed journal replay = %+v, err=%v", st, err)
	}

	// Tampered OptimisticWilsonLo or wrong requirement must reject replay.
	bad := j
	bad.Events = append([]Event(nil), j.Events...)
	tampered := receipt
	tampered.OptimisticWilsonLo = 0.1
	bad.Events[2].Curtailment = &tampered
	resealJournal(t, &bad)
	if _, err := bad.Replay(); err == nil {
		t.Fatal("replay accepted tampered OptimisticWilsonLo")
	}

	badField := j
	badField.Events = append([]Event(nil), j.Events...)
	badField.Events[2].EvidenceSHA256 = sessionHash("forged")
	resealJournal(t, &badField)
	if _, err := badField.Replay(); err == nil {
		t.Fatal("replay accepted extra field on point_curtailed")
	}
}
