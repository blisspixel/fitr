package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/automation"
	"github.com/blisspixel/fitr/internal/contextquality"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/fitting"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/role"
	"github.com/blisspixel/fitr/internal/score"
)

type tailorSiblingFixture struct {
	run          *autoExecution
	battery      []*record.Record
	contextPts   []*record.Record
	tailorID     string
	winnerDigest string
}

func setupTailorSiblingFixture(t *testing.T, confirmFail4096 bool) *tailorSiblingFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	autoLifecycleMust(t, err)
	t.Setenv("FITR_RESULTS", root)
	t.Setenv("FITR_BACKEND", "invalid-must-not-run")

	tailorPlan, f := initTailorSiblingPlan(t)
	runSiblingExplorationPhase(t, f)
	runSiblingConfirmationPhase(t, f, confirmFail4096)
	storeTailorSiblingSession(t, tailorPlan, f)
	return f
}

func initTailorSiblingPlan(t *testing.T) (fitting.Plan, *tailorSiblingFixture) {
	t.Helper()
	roles, records := autoStores()
	tasks, err := eval.LoadSpec()
	autoLifecycleMust(t, err)
	floor := 0.5
	tailorPlan, err := fitting.Draft(fitting.Request{
		RoleName: "coding", Scope: "qualify",
		Outcomes: []string{"structured_output"}, MinimumRate: &floor,
		Candidates: []string{"first", "second"}, ContextTokens: eval.NumCtx,
		UsableContextBytes: 4096, ContextTiers: []int{2048, 4096},
		CapacityKind: fitting.CapacityReserve, CapacityBytes: 4 << 30, ResidentLimitBytes: 22 << 30,
		Endpoint: "owned-process", EndpointSource: "owned-runtime", Locality: "owned-process",
		OwnedRuntime: true, Repeats: 3, BuildVersion: version, Now: time.Now(),
	}, tasks)
	autoLifecycleMust(t, err)
	spec := tailorPlan.Role
	_, err = roles.Define(spec)
	autoLifecycleMust(t, err)
	life, err := roles.LoadLifecycle(spec.Name)
	autoLifecycleMust(t, err)

	plan := autoLifecyclePlan(t, spec, life, records.Dir, "manual")
	autoLifecycleMust(t, bindAutoContextSchedule(&plan, []int{2048, 4096}, false))
	ctxReqs, ctxOut, err := automation.ContextPointBudget([]int{2048, 4096})
	autoLifecycleMust(t, err)
	plan.PointRequests += ctxReqs
	plan.PointRequestedOutputTokens += ctxOut
	plan.Limits.MaxRequests = 4 * plan.PointRequests
	plan.Limits.MaxRequestedOutputTokens = 4 * plan.PointRequestedOutputTokens

	run := &autoExecution{ctx: t.Context(), roles: roles, records: records, plan: plan, display: render.New("none")}
	f := &tailorSiblingFixture{run: run}
	for i, spd := range [2]float64{80, 20} {
		f.battery = append(f.battery, buildSiblingBatteryPoint(t, run.plan, i, spd, nil))
	}
	first := f.battery[0]
	f.run.plan.Provenance = *first.Manifest.Provenance
	f.run.plan.SoftwareSHA256 = first.Manifest.Provenance.SoftwareBuildSHA256
	f.run.plan.TaskSetSHA256 = first.Manifest.Provenance.TaskSetSHA256
	f.run.plan.SpecSHA256 = first.Manifest.Provenance.SpecSHA256
	f.run.plan.DeviceSHA256, err = autoDeviceDigest(first.Device)
	autoLifecycleMust(t, err)
	for i, pt := range f.battery {
		f.run.plan.Candidates[i].ArtifactDigest = pt.Manifest.Model.RuntimeBoundDigest()
	}
	autoLifecycleMust(t, f.run.plan.Seal(time.Now().Add(-time.Minute)))
	f.winnerDigest = f.battery[0].Manifest.Model.RuntimeBoundDigest()
	return tailorPlan, f
}

func runSiblingExplorationPhase(t *testing.T, f *tailorSiblingFixture) {
	t.Helper()
	expSeed, err := record.ContextTaskSeedSet(f.run.plan.SeedSet)
	autoLifecycleMust(t, err)
	expCtxPlan, err := contextquality.NewPlan(*f.run.plan.ContextPolicy, expSeed)
	autoLifecycleMust(t, err)
	for i, pt := range f.battery {
		f.contextPts = append(f.contextPts, buildSiblingContextPoint(t, f.run.plan, i, pt, expCtxPlan, f.run.plan.SeedSet, false))
	}
	f.run.session, err = (automation.Store{Results: f.run.records.Dir}).Create(f.run.plan)
	autoLifecycleMust(t, err)
	autoLifecycleCleanup(t, f.run.session)

	expGroup, err := f.run.group("exploration")
	autoLifecycleMust(t, err)
	expCtxGroup, err := f.run.contextGroup("exploration")
	autoLifecycleMust(t, err)
	for i := range f.battery {
		recordSiblingPhasePoint(t, f.run, "exploration", i, f.battery[i], f.contextPts[i], expGroup, expCtxGroup)
	}
	_, err = expCtxGroup.Close()
	autoLifecycleMust(t, err)
	expRef, err := expGroup.Close()
	autoLifecycleMust(t, err)
	autoLifecycleMust(t, f.run.session.Append(automation.Event{Action: "exploration_closed", StoreRef: &expRef}, time.Now()))
	_, state, err := f.run.session.Snapshot()
	autoLifecycleMust(t, err)
	autoLifecycleMust(t, f.run.compareExploration(state))
}

func runSiblingConfirmationPhase(t *testing.T, f *tailorSiblingFixture, confirmFail4096 bool) {
	t.Helper()
	_, state, err := f.run.session.Snapshot()
	autoLifecycleMust(t, err)
	if state.Phase != "confirmation" || state.Confirmation == nil || state.Confirmation.ContextPolicy == nil {
		t.Fatalf("exploration did not seal context confirmation plan: %+v", state)
	}
	confSeed, err := record.ContextTaskSeedSet(state.Confirmation.SeedSet)
	autoLifecycleMust(t, err)
	confCtxPlan, err := contextquality.NewPlan(*state.Confirmation.ContextPolicy, confSeed)
	autoLifecycleMust(t, err)

	confGroup, err := f.run.group("confirmation")
	autoLifecycleMust(t, err)
	confCtxGroup, err := f.run.contextGroup("confirmation")
	autoLifecycleMust(t, err)
	speeds := [2]float64{80, 20}
	for slot, position := range state.Confirmation.ExecutionOrder() {
		i := position - 1
		pt := buildSiblingBatteryPoint(t, f.run.plan, i, speeds[i], state.Confirmation)
		ctxPt := buildSiblingContextPoint(t, f.run.plan, i, pt, confCtxPlan, state.Confirmation.SeedSet, confirmFail4096 && i == 0)
		recordSiblingPhasePoint(t, f.run, "confirmation", slot, pt, ctxPt, confGroup, confCtxGroup)
	}
	_, err = confCtxGroup.Close()
	autoLifecycleMust(t, err)
	confRef, err := confGroup.Close()
	autoLifecycleMust(t, err)
	autoLifecycleMust(t, f.run.finishConfirmation(confRef))
}

func recordSiblingPhasePoint(t *testing.T, run *autoExecution, phase string, i int, pt, ctxPt *record.Record, group, ctxGroup record.ManagedStore) {
	t.Helper()
	autoLifecycleMust(t, run.session.Append(automation.Event{
		Action: "point_started", Phase: phase, Point: i + 1, RunID: pt.StableRunID(),
	}, time.Now()))
	_, err := run.session.Reserve(t.Context(), ollama.InferenceRequest{Kind: "generate", Model: pt.Model, MaxOutputTokens: 10})
	autoLifecycleMust(t, err)
	_, err = group.Save(pt)
	autoLifecycleMust(t, err)
	autoLifecycleMust(t, saveContextBesideBattery(ctxGroup, ctxPt, pt))
	autoLifecycleMust(t, run.session.Append(automation.Event{
		Action: "point_completed", Phase: phase, Point: i + 1,
		RunID: pt.StableRunID(), EvidenceSHA256: pt.Completion.EvidenceSHA256,
		ContextEvidenceSHA256: ctxPt.Completion.EvidenceSHA256,
	}, time.Now()))
}

func storeTailorSiblingSession(t *testing.T, tailorPlan fitting.Plan, f *tailorSiblingFixture) {
	t.Helper()
	store := fitting.Store{Results: resultsDir()}
	autoLifecycleMust(t, store.Create(fitting.Session{
		Schema: fitting.SessionSchema, Plan: tailorPlan, Phase: fitting.PhaseDelegated, AutoSessionID: f.run.plan.ID,
	}))
	f.tailorID = tailorPlan.ID
}

func buildSiblingBatteryPoint(t *testing.T, plan automation.Plan, index int, speed float64, confirmation *role.ConfirmationPlan) *record.Record {
	t.Helper()
	candidate := plan.Candidates[index]
	point := cliRoleConfirmationRecord(t, candidate.Model, speed, time.Now())
	if index == 0 {
		point.Memory.ResidentGB = 4.0
		point.Memory.ResidentBytes = 4 << 30
		point.Memory.AcceleratorBytes = 4 << 30
	} else {
		point.Memory.ResidentGB = 12.0
		point.Memory.ResidentBytes = 12 << 30
		point.Memory.AcceleratorBytes = 12 << 30
	}
	point.Device.Config = autoConfiguration(plan.Runtime)
	point.Device.GPUBackend = "vulkan"
	point.Device.InferenceDevice = "GPU"
	point.SeedSet = plan.SeedSet
	counts := map[string]int{}
	for trial := range point.Checks {
		check := &point.Checks[trial]
		check.Seed = eval.InstanceSeed(point.SeedSet, check.TaskID, counts[check.TaskID])
		counts[check.TaskID]++
	}
	profile, launch, err := plan.Runtime.ProfileDigests()
	autoLifecycleMust(t, err)
	point.RuntimeBinding = &record.RuntimeBinding{
		Schema: record.RuntimeBindingSchema, Kind: "owned_ollama",
		ProfileSHA256: profile, LaunchConfigurationSHA256: launch,
		ExecutableSHA256: plan.Runtime.ExecutableSHA256, ModelConfigurationSHA256: candidate.ModelConfigurationSHA256,
		ArtifactDigest: point.Manifest.Model.RuntimeBoundDigest(), RuntimeVersion: plan.Runtime.RuntimeVersion,
		OwnershipSHA256: autoLifecycleHash(plan.ID + point.StableRunID()),
	}
	point.RunID = ""
	autoLifecycleMust(t, prepareMockEvidence(point))
	if confirmation != nil {
		cliRoleFreshPoint(t, point, *confirmation, index, time.Now())
	}
	autoLifecycleMust(t, point.RuntimeBinding.ValidateFor(point.Manifest.Model))
	if issue := point.EvidenceIntegrityIssue(); issue != "" {
		t.Fatal(issue)
	}
	return point
}

func buildSiblingContextPoint(t *testing.T, plan automation.Plan, index int, battery *record.Record, ctxPlan contextquality.Plan, seedSet string, fail4096 bool) *record.Record {
	t.Helper()
	candidate := plan.Candidates[index]
	point := &record.Record{
		Model:     candidate.Model,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Level:     levelContext,
		Profile:   plan.Profile,
		SeedSet:   seedSet,
		Repeats:   1,
		NumCtx:    plan.Runtime.NumCtx,
		Device:    battery.Device,
		Memory:    battery.Memory,
		ModelMeta: battery.ModelMeta,
	}
	profile, launch, err := plan.Runtime.ProfileDigests()
	autoLifecycleMust(t, err)
	point.RuntimeBinding = &record.RuntimeBinding{
		Schema: record.RuntimeBindingSchema, Kind: "owned_ollama",
		ProfileSHA256: profile, LaunchConfigurationSHA256: launch,
		ExecutableSHA256: plan.Runtime.ExecutableSHA256, ModelConfigurationSHA256: candidate.ModelConfigurationSHA256,
		ArtifactDigest: battery.Manifest.Model.RuntimeBoundDigest(), RuntimeVersion: plan.Runtime.RuntimeVersion,
		OwnershipSHA256: autoLifecycleHash(plan.ID + "ctx-" + candidate.Model + seedSet),
	}
	autoLifecycleMust(t, prepareMockEvidence(point))
	// Clear mock checks/tasks and attach the exact sealed context-quality phase.
	point.Experiment = nil
	point.Checks = nil
	point.Manifest = nil
	point.Completion = nil
	point.TaskPlan = record.TaskPlan{Memory: true}
	autoLifecycleMust(t, point.PlanContextQuality(ctxPlan))
	observations := siblingDocumentAnswers(t, ctxPlan, fail4096)
	autoLifecycleMust(t, point.AttachContextQuality(ctxPlan, observations))
	autoLifecycleMust(t, point.AttachManifest(battery.Manifest.Model, plan.Provenance))
	prof, err := device.SelectProfile(plan.Profile, point.Device)
	autoLifecycleMust(t, err)
	point.Scorecard = score.Score(measure(point), prof)
	autoLifecycleMust(t, point.CompleteEvidence(prof))
	if err := validateAutoContextPoint(plan, point, seedSet, ctxPlan.PlanSHA256); err != nil {
		t.Fatalf("validateAutoContextPoint: %v", err)
	}
	return point
}

func siblingDocumentAnswers(t *testing.T, plan contextquality.Plan, fail4096 bool) []contextquality.Observation {
	t.Helper()
	observations := make([]contextquality.Observation, 0, len(plan.Cells))
	failedOne := false
	for idx, cell := range plan.Cells {
		task, err := contextquality.Generate(plan, idx+1)
		autoLifecycleMust(t, err)
		ans := siblingVisibleAnswer(t, task)
		if fail4096 && !failedOne && cell.PayloadUTF8Bytes == 4096 {
			ans = `{"entity":"wrong","value":"wrong","action":"wrong"}`
			failedOne = true
		}
		observations = append(observations, contextquality.Observation{
			CellID: cell.ID, PayloadSHA256: cell.PayloadSHA256, PromptSHA256: cell.PromptSHA256,
			Disposition: contextquality.Answered, Answer: ans,
		})
	}
	return observations
}

func siblingVisibleAnswer(t *testing.T, task contextquality.Task) string {
	t.Helper()
	match := func(pattern, text string) []string {
		got := regexp.MustCompile(pattern).FindStringSubmatch(text)
		if len(got) < 2 {
			t.Fatalf("pattern %s did not match", pattern)
		}
		return got
	}
	var entity, value string
	switch task.Cell.Family {
	case contextquality.IndirectRetrieval:
		site := match(`At station (\S+), which`, task.Prompt)[1]
		person := match(`(?m)^PERSON (\S+) AT `+regexp.QuoteMeta(site)+` JOB clock_sync CODE (\S+) *$`, task.Payload)
		entity, value = person[1], person[2]
	case contextquality.DistantDependency:
		entity = match(`effective route code for (\S+)\.`, task.Prompt)[1]
		route := match(`(?m)^REQUEST `+regexp.QuoteMeta(entity)+` ROUTE (\S+) *$`, task.Payload)[1]
		kind := "OVERRIDE"
		if strings.Contains(task.Payload, "RULE DEFAULT remains authoritative") {
			kind = "DEFAULT"
		}
		value = match(`(?m)^`+kind+` `+regexp.QuoteMeta(route)+` CODE (\S+) *$`, task.Payload)[1]
	case contextquality.InstructionRetention:
		entity = match(`approval rule to (\S+) and retain`, task.Prompt)[1]
		pattern := `(?m)^TICKET ` + regexp.QuoteMeta(entity) + ` CODE (\S+) APPROVED yes *$`
		if strings.Contains(task.Payload, "RULE BASELINE remains authoritative") {
			pattern = `(?m)^BASELINE ` + regexp.QuoteMeta(entity) + ` CODE (\S+) *$`
		}
		value = match(pattern, task.Payload)[1]
	default:
		t.Fatalf("unknown family %s", task.Cell.Family)
	}
	ans := map[string]string{"entity": entity, "value": value}
	if task.Cell.Family == contextquality.InstructionRetention {
		ans["action"] = "retain_audit"
		if strings.Contains(task.Payload, "action must be retain_backup") {
			ans["action"] = "retain_backup"
		}
	}
	raw, err := json.Marshal(ans)
	autoLifecycleMust(t, err)
	return string(raw)
}

func TestConnectedTailorValidDocumentSiblingCertifiesWinner(t *testing.T) {
	f := setupTailorSiblingFixture(t, false)
	session := loadFitting(t, f.tailorID)
	sources, notes := fittingObservationSources(session)
	if len(sources) != 2 || !sources[0].Confirmed || sources[0].ArtifactDigest != f.winnerDigest {
		t.Fatalf("expected winner battery+context sources, got len=%d notes=%v", len(sources), notes)
	}
	rec := session.Recommendation(sources...)
	if !rec.Qualified || rec.Scope.Artifact != f.winnerDigest {
		t.Fatalf("valid sibling winner did not qualify: %+v", rec)
	}
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdTailor(context.Background(), []string{"status", f.tailorID, "--display", "json"})
	})
	if code != exitUnresolved || stderr != "" || !strings.Contains(stdout, `"qualified": true`) || !strings.Contains(stdout, f.winnerDigest) {
		t.Fatalf("tailor status json exit=%d stderr=%s:\n%s", code, stderr, stdout)
	}
}

func TestConnectedTailorReportsOwnedProgressAndPrivateDevice(t *testing.T) {
	f := setupTailorSiblingFixture(t, false)
	session := loadFitting(t, f.tailorID)
	sources, notes := fittingObservationSources(session)
	if len(sources) != 2 || sources[0].DeviceKey == "" {
		t.Fatalf("fixture has no comparable winner: %v", notes)
	}
	key := sources[0].DeviceKey
	wantID := device.ShareFingerprintID(key)
	for _, mode := range []string{"plain", "json"} {
		stdout, stderr, code := captureCommandOutput(t, func() int {
			return cmdTailor(t.Context(), []string{"status", f.tailorID, "--display", mode})
		})
		if code != exitUnresolved || stderr != "" {
			t.Fatalf("%s status exit=%d stderr=%s", mode, code, stderr)
		}
		if strings.Contains(stdout, key) || !strings.Contains(stdout, wantID) {
			t.Errorf("%s receipt must publish only the opaque device ID", mode)
		}
		if strings.Contains(stdout, "completed evidence points 0 of 2") ||
			!strings.Contains(stdout, "2/2 exploration") || !strings.Contains(stdout, "2/2 confirmation") {
			t.Errorf("%s status must report the delegated journal's progress", mode)
		}
		if !strings.Contains(stdout, "confirmed model first") {
			t.Errorf("%s status did not identify the validated winner by name", mode)
		}
	}
}

func TestConnectedTailorRefusesMissingDocumentSiblingPack(t *testing.T) {
	f := setupTailorSiblingFixture(t, false)
	ctxStoreID, err := automation.ContextStoreID(f.run.plan, "confirmation")
	autoLifecycleMust(t, err)
	ctxDir := filepath.Join(resultsDir(), ".evidence-stores", ctxStoreID)
	if _, err := os.Stat(ctxDir); err != nil {
		t.Fatalf("expected confirmation context store at %s: %v", ctxDir, err)
	}
	autoLifecycleMust(t, os.RemoveAll(ctxDir))

	session := loadFitting(t, f.tailorID)
	sources, notes := fittingObservationSources(session)
	if len(sources) != 0 || !strings.Contains(strings.Join(notes, "\n"), "context evidence could not be resolved") {
		t.Fatalf("missing document sibling projected %d sources: %v", len(sources), notes)
	}
	if rec := session.Recommendation(sources...); rec.Qualified {
		t.Fatalf("missing document sibling still produced qualified recommendation: %+v", rec)
	}
	stdout, stderr, code := captureCommandOutput(t, func() int {
		return cmdTailor(context.Background(), []string{"status", f.tailorID, "--display", "plain"})
	})
	if code != exitUnresolved || stderr != "" || !strings.Contains(stdout, "nothing was certified") {
		t.Fatalf("plain status did not report refusal (code=%d stderr=%s):\n%s", code, stderr, stdout)
	}
	jsonOut, stderr, code := captureCommandOutput(t, func() int {
		return cmdTailor(context.Background(), []string{"status", f.tailorID, "--display", "json"})
	})
	if code != exitUnresolved || stderr != "" || strings.Contains(jsonOut, `"qualified": true`) {
		t.Fatalf("json status promoted candidate with missing document sibling (code=%d stderr=%s):\n%s", code, stderr, jsonOut)
	}
}

func TestConnectedTailorRefusesInsufficientDocumentSiblingFloor(t *testing.T) {
	f := setupTailorSiblingFixture(t, true)
	session := loadFitting(t, f.tailorID)
	sources, notes := fittingObservationSources(session)
	if len(sources) != 0 || !strings.Contains(strings.Join(notes, "\n"), "nothing was certified") {
		t.Fatalf("insufficient document sibling projected %d sources: %v", len(sources), notes)
	}
	if rec := session.Recommendation(sources...); rec.Qualified {
		t.Fatalf("insufficient document sibling qualified winner: %+v", rec)
	}
	jsonOut, stderr, code := captureCommandOutput(t, func() int {
		return cmdTailor(context.Background(), []string{"status", f.tailorID, "--display", "json"})
	})
	if code != exitUnresolved || stderr != "" || strings.Contains(jsonOut, `"qualified": true`) {
		t.Fatalf("tailor status json promoted candidate with insufficient document floor (code=%d stderr=%s):\n%s", code, stderr, jsonOut)
	}
}
