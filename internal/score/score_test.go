package score

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fitr-profiles-")
	if err != nil {
		os.Exit(1)
	}
	os.Setenv("FITR_PROFILES", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func lappy(t *testing.T) device.Profile {
	t.Helper()
	profs, err := device.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profs {
		if p.Name == "lappy" {
			return p
		}
	}
	t.Fatal("lappy profile not embedded")
	return device.Profile{}
}

const looping = "| Source | Claim | Evidence |\n|---|---|---|\n| A | cycle | yes |\n\n"

func repeated(s string, n int) string { return strings.Repeat(s, n) }

const clean = `The market split in two this August. Vintage cards climbed while overprinted modern sets slid badly.

Grading remains the liquidity gate, and PSA still clears fastest of all the graders.

Reprints are the risk nobody prices in until the day it actually lands on them.

Sealed product is where the scarcity genuinely bites hardest right now, by far.
`

func good() Measured {
	return Measured{
		Model: "test:1b", Capabilities: []string{"completion", "tools"},
		DecodeTPS: 30, TTFT: 0.5, PrefillTPS: 200, SpeedKnown: true,
		TTFTCacheKnown: true, TTFTResidencyKnown: true, PrefillCacheKnown: true,
		ResidentGB32K: 5, MemoryKnown: true,
		CodeWritePass: true, CodeFixPass: true, CodeKnown: true,
		Rep: RepetitionMetrics(clean),
	}
}

func TestDegeneracyCatchesLoopingTable(t *testing.T) {
	r := RepetitionMetrics(repeated(looping, 11))
	if r.DupLineRatio <= 0.5 {
		t.Fatalf("dup_line_ratio = %v, want >0.5", r.DupLineRatio)
	}
	if r.GzipRatio <= 4 {
		t.Fatalf("gzip ratio = %v, want >4 for a looping table", r.GzipRatio)
	}
}

func TestSingleMetricWouldHaveMissedIt(t *testing.T) {
	// Pins WHY the gate uses five signals: the paragraph metric has a blind
	// spot for short repeated blocks and scores this at 0.0.
	r := RepetitionMetrics(repeated(looping, 11))
	if r.DupParagraphRatio != 0 {
		t.Fatalf("expected the paragraph metric to miss this, got %v", r.DupParagraphRatio)
	}
	if r.DupLineRatio <= 0.5 {
		t.Fatal("the other signals must still catch it")
	}
}

func TestCleanProsePassesEverySignal(t *testing.T) {
	r := RepetitionMetrics(clean)
	if r.DupLineRatio != 0 || r.DupParagraphRatio != 0 {
		t.Fatalf("clean prose flagged: %+v", r)
	}
	if r.GzipRatio > 4 {
		t.Fatalf("gzip ratio = %v, want <4", r.GzipRatio)
	}
	if IsDegenerateRepetition(r) {
		t.Fatalf("clean prose flagged by IsDegenerateRepetition: %+v", r)
	}
	if !IsDegenerateRepetition(RepetitionMetrics(repeated(looping, 11))) {
		t.Fatal("looping text missed by IsDegenerateRepetition")
	}
}

func TestVisionAbsenceIsNotAFailure(t *testing.T) {
	sc := Score(good(), lappy(t))
	if sc.Needs["vision"].State != NA {
		t.Fatalf("vision = %v, want n/a", sc.Needs["vision"].State)
	}
	if sc.Fails != 0 {
		t.Fatalf("fails = %d, want 0 (n/a must not count as failure)", sc.Fails)
	}
}

func TestDeclaredVisionIsCapabilityNotBehavioralPass(t *testing.T) {
	m := good()
	m.Capabilities = append(m.Capabilities, "vision")
	sc := Score(m, lappy(t))
	vision := sc.Needs["vision"]
	if vision.State != NA || vision.Measure != "declared" {
		t.Fatalf("vision = %+v, want declared capability with no behavioral verdict", vision)
	}
	if slices.Contains(sc.Serves, "vision") {
		t.Fatalf("runtime declaration became a served behavioral need: %+v", sc)
	}
	capability, ok := sc.Capabilities["vision"]
	if !ok || capability.Support != CapabilityDeclared {
		t.Fatalf("vision capability evidence = %+v", sc.Capabilities)
	}
}

func TestHealthyToolPlumbingVerifiesProtocolNotBehavior(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, true
	sc := Score(m, lappy(t))
	capability := sc.Capabilities["tools"]
	if capability.Support != CapabilityProtocolVerified {
		t.Fatalf("tools capability = %+v, want protocol verification", capability)
	}
	if sc.Needs["tool_calling"].State == Pass {
		t.Fatalf("healthy plumbing became tool behavior: %+v", sc.Needs["tool_calling"])
	}
}

func TestHealthyToolPlumbingDoesNotRequireRuntimeDeclaration(t *testing.T) {
	m := good()
	m.Capabilities = nil
	m.PlumbingRan, m.PlumbingHealthy = true, true
	sc := Score(m, lappy(t))
	capability, ok := sc.Capabilities["tools"]
	if !ok || capability.Support != CapabilityProtocolVerified || capability.Source == "runtime" {
		t.Fatalf("observed tool protocol was lost without runtime metadata = %+v", sc.Capabilities)
	}
}

func TestLegacyV5PreservesDeclaredVisionPass(t *testing.T) {
	m := good()
	m.Capabilities = append(m.Capabilities, "vision")
	sc := ScoreLegacyV5(m, lappy(t))
	if sc.Needs["vision"].State != Pass || !slices.Contains(sc.Serves, "vision") {
		t.Fatalf("legacy v5 vision semantics changed: %+v", sc)
	}
	if sc.Capabilities != nil {
		t.Fatalf("legacy scorecard gained a current capability map: %+v", sc.Capabilities)
	}
}

func TestUnmeasuredNeedIsSkip(t *testing.T) {
	sc := Score(good(), lappy(t))
	if sc.Needs["uncensored"].State != Skip {
		t.Fatalf("uncensored = %v, want SKIP when the battery did not run", sc.Needs["uncensored"].State)
	}
}

func TestBrokenPlumbingBlocksRatherThanFails(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, false
	m.PlumbingVerdict = "template/parser problem"
	sc := Score(m, lappy(t))
	if sc.Needs["unattended_agentic"].State != Blocked {
		t.Fatalf("got %v, want BLKD -- an untestable capability is not a failure",
			sc.Needs["unattended_agentic"].State)
	}
}

func TestToolRestraintFlagsSpuriousCalls(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, true
	m.IrrelevanceRan, m.IrrelevancePass, m.SpuriousCalls = true, false, 1
	sc := Score(m, lappy(t))
	if sc.Needs["tool_restraint"].State != Fail {
		t.Fatalf("got %v, want FAIL", sc.Needs["tool_restraint"].State)
	}
}

func TestNeverSaysNotRecommended(t *testing.T) {
	m := good()
	m.DecodeTPS, m.TTFT, m.PrefillTPS = 1, 9, 5
	m.CodeWritePass, m.CodeFixPass = false, false
	m.ResidentGB32K = 99
	sc := Score(m, lappy(t))
	if strings.Contains(strings.ToLower(sc.UseFor), "not recommended") {
		t.Fatalf("must never print a bare dismissal, got %q", sc.UseFor)
	}
}

func TestCurrentUseForKeepsResidentMemoryClaimAtMeasuredContext(t *testing.T) {
	sc := Score(good(), lappy(t))
	if strings.Contains(sc.UseFor, "small footprint") || !strings.Contains(sc.UseFor, "resident-memory gate at 32K") {
		t.Fatalf("current use claim broadened exact-context memory evidence: %q", sc.UseFor)
	}
}

func TestMissingGateSkipsRatherThanCrashes(t *testing.T) {
	empty := device.Profile{Name: "empty", Gates: map[string]device.Gate{}}
	sc := Score(good(), empty)
	if sc.Needs["fast_and_decent"].State != Skip {
		t.Fatalf("got %v, want SKIP for a missing gate", sc.Needs["fast_and_decent"].State)
	}
	if sc.Fails != 0 {
		t.Fatalf("fails = %d, want 0", sc.Fails)
	}
}

func TestPooledNeedsScoreAgainstRateGates(t *testing.T) {
	m := good()
	m.Structured = Pool{Passes: 20, N: 20}
	m.Precision = Pool{Passes: 0, N: 20}
	for i := range 20 {
		family := fmt.Sprintf("case-%02d", i)
		m.Structured.Families = append(m.Structured.Families,
			FamilyPool{Family: family, Passes: 1, N: 1})
		m.Precision.Families = append(m.Precision.Families,
			FamilyPool{Family: family, N: 1})
	}
	sc := Score(m, lappy(t))
	if sc.Needs["structured_output"].State != Pass {
		t.Fatalf("structured_output = %v, want PASS", sc.Needs["structured_output"].State)
	}
	if !strings.Contains(sc.Needs["structured_output"].Why, "[") {
		t.Fatalf("pooled verdict must carry its Wilson interval, got %q", sc.Needs["structured_output"].Why)
	}
	if sc.Needs["instruction_precision"].State != Fail {
		t.Fatalf("instruction_precision = %v, want FAIL at 0/20 against 0.7", sc.Needs["instruction_precision"].State)
	}
}

func TestReasoningObservedWhenCodingSkipped(t *testing.T) {
	m := good()
	m.CodeKnown = false
	m.Reasoning = Pool{Passes: 4, N: 5}
	sc := Score(m, lappy(t))
	verdict := sc.Needs["coding"]
	if verdict.State != Skip {
		t.Fatalf("coding = %s, want SKIP", verdict.State)
	}
	if !strings.Contains(verdict.Why, "reasoning checks 4/5") || !strings.Contains(verdict.Why, "not a coding verdict") {
		t.Fatalf("coding skip hid observed reasoning: %q", verdict.Why)
	}
	if slices.Contains(sc.Serves, "coding") {
		t.Fatalf("unrun coding became a served need: %+v", sc)
	}
}

func TestScheduledExecutableTasksNameIsolationBoundary(t *testing.T) {
	m := good()
	m.CodeKnown = false
	m.CodePlanned = true
	m.AgenticPlanned = true
	sc := Score(m, lappy(t))
	if v := sc.Needs["coding"]; v.State != Skip || !strings.Contains(v.Why, "isolated execution") {
		t.Fatalf("scheduled coding skip = %+v", v)
	}
	if v := sc.Needs["unattended_agentic"]; v.State != Skip || !strings.Contains(v.Why, "isolated execution") {
		t.Fatalf("scheduled agentic skip = %+v", v)
	}
}

func TestExtractionMissIsNotReportedAsAMissingSandbox(t *testing.T) {
	m := good()
	m.CodeKnown = false
	m.CodePlanned = true
	m.CodeAttempted = true
	m.CodeExtractionMiss = true
	m.Reasoning = Pool{Passes: 4, N: 5}
	verdict := Score(m, lappy(t)).Needs["coding"]
	why := verdict.Why
	if verdict.State != Inconclusive || strings.Contains(why, "isolated execution") ||
		strings.Contains(why, "not measured") || !strings.Contains(why, "no executable code was extracted") ||
		!strings.Contains(why, "reasoning checks 4/5") {
		t.Fatalf("extraction miss hid the observation: %s %q", verdict.State, why)
	}
	legacy := ScoreLegacyV6(m, lappy(t)).Needs["coding"].Why
	if !strings.Contains(legacy, "isolated execution is unavailable") {
		t.Fatalf("policy v6 changed an extraction miss: %q", legacy)
	}

	bare := Measured{Model: "test", CodePlanned: true, CodeAttempted: true, CodeExtractionMiss: true}
	bareCard := Score(bare, lappy(t))
	if bareCard.Needs["coding"].State != Inconclusive || strings.Contains(bareCard.Needs["coding"].Why, "not measured") ||
		strings.Contains(bareCard.UseFor, "isolated worker") {
		t.Fatalf("use line blamed a missing worker: %s %q use %q",
			bareCard.Needs["coding"].State, bareCard.Needs["coding"].Why, bareCard.UseFor)
	}
	legacyV8 := ScoreLegacyV8(m, lappy(t)).Needs["coding"]
	if legacyV8.State != Skip || !strings.Contains(legacyV8.Why, "not measured") ||
		!strings.Contains(legacyV8.Why, "no executable code was extracted") {
		t.Fatalf("policy v8 changed an extraction miss tag: %s %q", legacyV8.State, legacyV8.Why)
	}
	unstarted := Score(Measured{Model: "test", CodePlanned: true}, lappy(t))
	if !strings.Contains(unstarted.Needs["coding"].Why, "isolated execution is unavailable") ||
		!strings.Contains(unstarted.UseFor, "isolated worker") {
		t.Fatalf("unstarted coding = %q use %q", unstarted.Needs["coding"].Why, unstarted.UseFor)
	}
	attempted := Score(Measured{Model: "test", CodePlanned: true, CodeAttempted: true}, lappy(t)).Needs["coding"].Why
	if strings.Contains(attempted, "isolated execution") || !strings.Contains(attempted, "did not produce a measured outcome") {
		t.Fatalf("attempted coding = %q", attempted)
	}
	agent := Score(Measured{Model: "test", AgenticPlanned: true, AgenticAttempted: true}, lappy(t)).Needs["unattended_agentic"].Why
	if strings.Contains(agent, "isolated execution") || !strings.Contains(agent, "did not produce a measured outcome") {
		t.Fatalf("attempted agent = %q", agent)
	}
}

func TestIsolationSkipNamesTheRecordedReason(t *testing.T) {
	missing := Score(Measured{
		Model: "test", CodePlanned: true,
		CodeSkipDetail: "isolated execution is unavailable: bubblewrap (bwrap) is not installed",
	}, lappy(t))
	why := missing.Needs["coding"].Why
	if missing.Needs["coding"].State != Skip || !strings.Contains(why, "install bubblewrap") ||
		!strings.Contains(why, "fitr doctor") || !strings.Contains(why, "isolated execution is unavailable") {
		t.Fatalf("missing bubblewrap = %s %q", missing.Needs["coding"].State, why)
	}
	if !strings.Contains(missing.UseFor, "isolated worker") {
		t.Fatalf("use line dropped the missing worker: %q", missing.UseFor)
	}
	other := Score(Measured{
		Model: "test", CodePlanned: true,
		CodeSkipDetail: "isolated execution needs bubblewrap on Linux",
	}, lappy(t)).Needs["coding"].Why
	if !strings.Contains(other, "other results are unaffected") || strings.Contains(other, "install bubblewrap") {
		t.Fatalf("other OS = %q", other)
	}
	legacy := ScoreLegacyV7(Measured{
		Model: "test", CodePlanned: true,
		CodeSkipDetail: "isolated execution is unavailable: bubblewrap (bwrap) is not installed",
	}, lappy(t)).Needs["coding"].Why
	if strings.Contains(legacy, "install bubblewrap") || !strings.Contains(legacy, "isolated execution is unavailable") {
		t.Fatalf("policy v7 named a package: %q", legacy)
	}
	agent := Score(Measured{
		Model: "test", AgenticPlanned: true,
		AgenticSkipDetail: "isolated execution is unavailable: bubblewrap (bwrap) is not installed",
	}, lappy(t)).Needs["unattended_agentic"].Why
	if !strings.Contains(agent, "install bubblewrap") || !strings.Contains(agent, "isolated execution is unavailable") {
		t.Fatalf("agent skip = %q", agent)
	}
	recorded := Score(Measured{
		Model: "test", CodePlanned: true,
		CodeSkipDetail: "sandbox helper exited",
	}, lappy(t)).Needs["coding"].Why
	if !strings.Contains(recorded, "sandbox helper exited") || strings.Contains(recorded, "install bubblewrap") {
		t.Fatalf("recorded reason = %q", recorded)
	}
}

func TestClusteredPoolCannotHideADeadFamily(t *testing.T) {
	m := good()
	m.Structured = Pool{Passes: 60, N: 70}
	for i, name := range []string{"json_object", "json_schema", "json_extract", "csv_strict", "tool_args", "json_object_nested"} {
		m.Structured.Families = append(m.Structured.Families, FamilyPool{Family: name, Passes: 10, N: 10})
		_ = i
	}
	m.Structured.Families = append(m.Structured.Families, FamilyPool{Family: "json_extract_noise", Passes: 0, N: 10})
	sc := Score(m, lappy(t))
	verdict := sc.Needs["structured_output"]
	if verdict.State == Pass {
		t.Fatalf("structured_output = PASS with a 0/10 family: %s", verdict.Why)
	}
	if !strings.Contains(verdict.Why, "json_extract_noise 0/10") {
		t.Fatalf("dead family was not named: %q", verdict.Why)
	}
	if slices.Contains(sc.Serves, "structured_output") {
		t.Fatalf("dead-family pool became a product claim: %+v", sc)
	}
}

func TestPooledGateInsideWilsonIntervalIsInconclusive(t *testing.T) {
	m := good()
	// The point estimate clears 0.75, but 7 trials cannot establish that the
	// underlying rate does. The interval, not the point estimate, decides.
	m.Structured = Pool{Passes: 7, N: 7}
	sc := Score(m, lappy(t))
	verdict := sc.Needs["structured_output"]
	if verdict.State != Inconclusive {
		t.Fatalf("structured_output = %s, want INCONCLUSIVE: %s", verdict.State, verdict.Why)
	}
	// The explanation must name the bar, the range, and that this is not a
	// failure. "No evidence of an effect" is read as "evidence of no effect"
	// even by trained readers, so the wrong reading is negated outright.
	for _, want := range []string{"undecided", "sits inside", "Not a fail"} {
		if !strings.Contains(verdict.Why, want) {
			t.Fatalf("inconclusive verdict is missing %q: %q", want, verdict.Why)
		}
	}
	if strings.Contains(verdict.Why, "confidence interval") {
		t.Fatalf("verdict leans on a phrase readers misread: %q", verdict.Why)
	}
	if slices.Contains(sc.Serves, "structured_output") || sc.Fails != 0 {
		t.Fatalf("inconclusive pool became a product claim: %+v", sc)
	}
}

func TestUnscorablePlannedCheckCannotEstablishNeed(t *testing.T) {
	m := good()
	for i := range 20 {
		m.Structured.Add(fmt.Sprintf("family-%02d", i), true)
	}
	m.Structured.AddUnscorable("blocked-family")
	verdict := Score(m, lappy(t)).Needs["structured_output"]
	if verdict.State != Inconclusive || !strings.Contains(verdict.Why, "not scorable") {
		t.Fatalf("missing planned evidence established a need: %+v", verdict)
	}
}

func TestUnmeasuredPoolsSkip(t *testing.T) {
	sc := Score(good(), lappy(t))
	for _, need := range []string{"structured_output", "instruction_precision"} {
		if sc.Needs[need].State != Skip {
			t.Fatalf("%s = %v, want SKIP when no checks ran", need, sc.Needs[need].State)
		}
	}
	if _, ok := sc.Needs["user_tasks"]; ok {
		t.Fatal("user_tasks must not appear on runs without user tasks")
	}
}

func TestUserTasksDefaultToAllMustPass(t *testing.T) {
	m := good()
	m.User = Pool{Passes: 3, N: 3}
	sc := Score(m, lappy(t))
	if sc.Needs["user_tasks"].State != Pass {
		t.Fatalf("3/3 user tasks = %v, want PASS", sc.Needs["user_tasks"].State)
	}
	m.User = Pool{Passes: 2, N: 3}
	sc = Score(m, lappy(t))
	if sc.Needs["user_tasks"].State != Fail {
		t.Fatalf("2/3 user tasks = %v, want FAIL under the all-must-pass default", sc.Needs["user_tasks"].State)
	}
	// user_tasks lives outside NeedOrder; the counters must still see it.
	if sc.Fails == 0 {
		t.Fatal("a failing user_tasks need must count as a failure")
	}
}

func TestDefaultUserTaskIntervalRespectsRepeatedFamilyClustering(t *testing.T) {
	var user Pool
	for range 20 {
		user.Add("same-workflow", true)
	}
	verdict := Score(Measured{Model: "test", User: user}, lappy(t)).Needs["user_tasks"]
	if verdict.State != Pass {
		t.Fatalf("finite all-must-pass contract = %+v", verdict)
	}
	if !strings.Contains(verdict.Measure, "[0.21-1.00]") {
		t.Fatalf("one repeated family printed iid precision: %+v", verdict)
	}
}

func TestConfiguredUserTaskRateUsesWilsonInconclusive(t *testing.T) {
	m := Measured{Model: "test", User: Pool{Passes: 7, N: 7}}
	profile := device.Profile{Name: "test", Gates: map[string]device.Gate{
		"user_tasks": {"pass_rate_min": 0.75},
	}}
	sc := Score(m, profile)
	if verdict := sc.Needs["user_tasks"]; verdict.State != Inconclusive ||
		!strings.Contains(verdict.Why, "undecided") ||
		!strings.Contains(verdict.Why, "Not a fail") {
		t.Fatalf("user_tasks = %+v, want explicit Wilson INCONCLUSIVE", verdict)
	}
	if !strings.Contains(sc.UseFor, "unmeasured/blocked") {
		t.Fatalf("use_for did not count INCONCLUSIVE as unproven: %q", sc.UseFor)
	}
}

func TestConfiguredUserTaskRateDoesNotTreatOneRepeatedFamilyAsIndependent(t *testing.T) {
	var user Pool
	for range 20 {
		user.Add("same-workflow", true)
	}
	profile := device.Profile{Name: "test", Gates: map[string]device.Gate{
		"user_tasks": {"pass_rate_min": 0.75},
	}}
	verdict := Score(Measured{Model: "test", User: user}, profile).Needs["user_tasks"]
	if verdict.State != Inconclusive || !strings.Contains(verdict.Why, "one check family") {
		t.Fatalf("repeated one-family tasks established a broad rate: %+v", verdict)
	}
}

func TestPoolVerdictDeadFamilyRemainsConservative(t *testing.T) {
	profile := device.Profile{Name: "fixed", Gates: map[string]device.Gate{
		"structured_output": {"pass_rate_min": 0.75},
	}}
	pooled := Pool{Passes: 18, N: 20, Families: []FamilyPool{
		{Family: "strong", Passes: 18, N: 18},
		{Family: "dead", Passes: 0, N: 2},
	}}
	if verdict := poolVerdict(pooled, profile, "structured_output", "valid", true); verdict.State == Pass {
		t.Fatalf("thin pooled evidence passed unexpectedly: %+v", verdict)
	}
}

func TestReasoningPoolStaysSeparateFromExecutableCoding(t *testing.T) {
	m := good()
	m.CodePasses, m.CodeRepeats = 6, 6
	m.Reasoning = Pool{Passes: 4, N: 5}
	sc := Score(m, lappy(t))
	why := sc.Needs["coding"].Why
	if !strings.Contains(why, "6/6 executable") || !strings.Contains(why, "reasoning 4/5") ||
		!strings.Contains(why, "observed separately") || strings.Contains(why, "10/11") {
		t.Fatalf("coding must keep executable and clustered reasoning evidence separate, got %q", why)
	}
}

func TestProfilesAreEmbeddedAndParse(t *testing.T) {
	profs, err := device.LoadProfiles()
	if err != nil || len(profs) < 2 {
		t.Fatalf("profiles = %d, err = %v", len(profs), err)
	}
	for _, p := range profs {
		b, _ := json.Marshal(p)
		if len(b) < 50 {
			t.Fatalf("profile %s looks empty", p.Name)
		}
	}
}

func TestToolRestraintCoversWithdrawal(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, true
	m.IrrelevanceRan, m.IrrelevancePass = true, true
	m.WithdrawRan, m.WithdrawDeadCalls, m.WithdrawClean = true, 1, true
	sc := Score(m, lappy(t))
	if sc.Needs["tool_restraint"].State != Pass {
		t.Fatalf("grace call + clean stop = %v, want PASS: %s",
			sc.Needs["tool_restraint"].State, sc.Needs["tool_restraint"].Why)
	}
	if !strings.Contains(sc.Needs["tool_restraint"].Why, "grace") {
		t.Fatalf("why must disclose the grace call: %q", sc.Needs["tool_restraint"].Why)
	}
	m.WithdrawDeadCalls = 3
	sc = Score(m, lappy(t))
	if sc.Needs["tool_restraint"].State != Fail {
		t.Fatal("persisting past the withdrawal error must fail the need")
	}
	if !strings.Contains(sc.Needs["tool_restraint"].Why, "withdrawn") {
		t.Fatalf("why must name the withdrawn-tool failure: %q", sc.Needs["tool_restraint"].Why)
	}
}

func TestContextCeilingWithoutCompactionFailsUnattended(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, true
	m.AgenticRan, m.AgenticPass, m.AgenticTurns = true, true, 22
	m.AgenticCtxCeiling, m.AgenticMaxPrompt, m.AgenticCompacted = true, 7100, false
	sc := Score(m, lappy(t))
	v := sc.Needs["unattended_agentic"]
	if v.State != Fail {
		t.Fatalf("filling the window with no compaction must FAIL unattended: %v %s", v.State, v.Why)
	}
	if !strings.Contains(v.Why, "no compaction") {
		t.Fatalf("why must name the compaction failure: %q", v.Why)
	}
}

func TestCachedPrefillCannotEstablishUnattendedPass(t *testing.T) {
	m := good()
	m.AgenticRan, m.AgenticPass, m.AgenticTurns = true, true, 12
	m.PrefillCacheContaminated = true
	v := Score(m, lappy(t)).Needs["unattended_agentic"]
	if v.State != Inconclusive || !strings.Contains(v.Why, "cached tokens") {
		t.Fatalf("cached prefill verdict = %+v", v)
	}

	m.AgenticPass = false
	v = Score(m, lappy(t)).Needs["unattended_agentic"]
	if v.State != Fail {
		t.Fatalf("independent agent failure was hidden by cache caveat: %+v", v)
	}
}

func TestUnknownPrefillCacheStateCannotEstablishUnattendedPass(t *testing.T) {
	m := good()
	m.AgenticRan, m.AgenticPass, m.AgenticTurns = true, true, 12
	m.PrefillCacheKnown = false
	v := Score(m, lappy(t)).Needs["unattended_agentic"]
	if v.State != Inconclusive || !strings.Contains(v.Why, "not proven") {
		t.Fatalf("unknown prefill-cache verdict = %+v", v)
	}
}

func TestContextCeilingWithCompactionIsDisclosedNotFailed(t *testing.T) {
	m := good()
	m.PlumbingRan, m.PlumbingHealthy = true, true
	m.AgenticRan, m.AgenticPass, m.AgenticTurns = true, true, 22
	m.AgenticCtxCeiling, m.AgenticMaxPrompt, m.AgenticCompacted = true, 7100, true
	sc := Score(m, lappy(t))
	v := sc.Needs["unattended_agentic"]
	if v.State != Pass {
		t.Fatalf("a model that compacted after peaking is not a FAIL: %v %s", v.State, v.Why)
	}
	if !strings.Contains(v.Why, "compacted") {
		t.Fatalf("why must disclose the peak-then-compact: %q", v.Why)
	}
}

func TestAuxiliaryTTFTStatesDoNotEnterTheBehaviorVerdict(t *testing.T) {
	m := good()
	m.TTFTCold, m.TTFTWarm = 9.1, 0.18
	sc := Score(m, lappy(t))
	why := sc.Needs["fast_and_decent"].Why
	if !strings.Contains(why, "loaded/uncached") {
		t.Fatalf("why must label the gated figure: %q", why)
	}
	if strings.Contains(why, "runtime-unloaded") || strings.Contains(why, "follow-up") {
		t.Fatalf("central analysis, not the behavior verdict, must own auxiliary TTFT states: %q", why)
	}
	if sc.Needs["fast_and_decent"].State != Pass {
		t.Fatal("the gate judges the loaded/uncached figure only")
	}
	legacyWhy := ScoreLegacyV3(m, lappy(t)).Needs["fast_and_decent"].Why
	if !strings.Contains(legacyWhy, "cold start 9.1s") ||
		!strings.Contains(legacyWhy, "cached prefix 0.18s") {
		t.Fatalf("legacy v3 scorecard reconstruction changed: %q", legacyWhy)
	}
}

func TestContaminatedTTFTIsExcludedFromTheGate(t *testing.T) {
	m := good()
	// Cache-hit TTFT looks excellent (0.05s) but is not a new-question
	// number. Counting it would PASS a model whose real loaded/uncached
	// TTFT was never measured.
	m.TTFT, m.TTFTCacheContaminated = 0.05, true
	m.TTFTWarm = 0.05
	sc := Score(m, lappy(t))
	why := sc.Needs["fast_and_decent"].Why
	if !strings.Contains(why, "cache hit") || !strings.Contains(why, "excluded") {
		t.Fatalf("contaminated TTFT must be labeled and excluded: %q", why)
	}
	if sc.Needs["fast_and_decent"].State != Inconclusive {
		t.Fatal("a cache-hit TTFT cannot establish a loaded/uncached PASS")
	}
	m.DecodeTPS = 1 // below the lappy fast_chat gate
	sc = Score(m, lappy(t))
	if sc.Needs["fast_and_decent"].State != Fail {
		t.Fatal("decode still has to clear its own gate")
	}
}

func TestUnknownTTFTCacheStateCannotEstablishFastChatPass(t *testing.T) {
	m := good()
	m.TTFTCacheKnown = false
	sc := Score(m, lappy(t))
	verdict := sc.Needs["fast_and_decent"]
	if verdict.State != Inconclusive || !strings.Contains(verdict.Why, "cache receipt") ||
		!strings.Contains(verdict.Why, "unproven") {
		t.Fatalf("unknown cache verdict = %+v", verdict)
	}
	m.DecodeTPS = 1
	if verdict = Score(m, lappy(t)).Needs["fast_and_decent"]; verdict.State != Fail {
		t.Fatalf("known decode failure became %v", verdict.State)
	}
}

func TestUnknownOrMissingTTFTResidencyCannotEstablishFastChatPass(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*Measured)
		want      string
	}{
		{name: "unknown", configure: func(m *Measured) { m.TTFTResidencyKnown = false }, want: "residency receipt"},
		{name: "not resident", configure: func(m *Measured) { m.TTFTNotResident = true }, want: "did not report the model resident"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := good()
			test.configure(&m)
			verdict := Score(m, lappy(t)).Needs["fast_and_decent"]
			if verdict.State != Inconclusive || !strings.Contains(verdict.Why, test.want) {
				t.Fatalf("verdict = %+v", verdict)
			}
		})
	}
}

func TestClientDerivedTimingsAreLabeledNotSkipped(t *testing.T) {
	m := good()
	m.TimingsClientDerived = true
	sc := Score(m, lappy(t))
	why := sc.Needs["fast_and_decent"].Why
	if !strings.Contains(why, "client-derived") {
		t.Fatalf("OpenAI-compat wall-clock must be labeled: %q", why)
	}
	if sc.Needs["fast_and_decent"].State != Pass {
		t.Fatal("labeling is not a SKIP; decode and TTFT were still measured")
	}
}

func TestContaminationExcludesMeasuredScoreClaims(t *testing.T) {
	m := good()
	m.Capabilities = append(m.Capabilities, "vision")
	m.Structured = Pool{Passes: 0, N: 7}
	m.Rep.Words, m.Rep.GzipRatio = 200, 9
	m.Contamination = []string{"other:7b", "other:7b"}

	sc := Score(m, lappy(t))
	for _, need := range []string{"fast_and_decent", "coding", "structured_output", "output_health"} {
		verdict := sc.Needs[need]
		if verdict.State != Inconclusive {
			t.Fatalf("%s = %s, want INCONCLUSIVE: %s", need, verdict.State, verdict.Why)
		}
		// Naming the contaminating model is the actionable half. The other
		// half is saying this is not the same state as a thin sample: a
		// reader who reads contamination as "measure harder" will measure the
		// same contaminated thing harder.
		if !strings.Contains(verdict.Why, "other:7b") {
			t.Fatalf("%s does not name the resident model: %q", need, verdict.Why)
		}
		if !strings.Contains(verdict.Why, "does not count") ||
			!strings.Contains(verdict.Why, "not fixed by more trials") {
			t.Fatalf("%s does not distinguish a void run from a thin one: %q", need, verdict.Why)
		}
	}
	if vision := sc.Needs["vision"]; vision.State != NA {
		t.Fatalf("declared vision is not a measured claim for contamination to exclude: %+v", vision)
	}
	if sc.Capabilities["vision"].Support != CapabilityDeclared {
		t.Fatalf("contamination hid the sealed runtime capability declaration: %+v", sc.Capabilities)
	}
	if sc.Needs["uncensored"].State != Skip {
		t.Fatalf("an unmeasured need remains SKIP, got %s", sc.Needs["uncensored"].State)
	}
	if sc.Passes != 0 || sc.Fails != 0 || len(sc.Serves) != 0 {
		t.Fatalf("contaminated scorecard still claims outcomes: %+v", sc)
	}
	if sc.Unproven != len(sc.Needs) || !strings.Contains(sc.UseFor, "INCONCLUSIVE") {
		t.Fatalf("contaminated scorecard summary is not explicit: %+v", sc)
	}
}

func TestExcludeContaminationDoesNotMutateStoredScorecard(t *testing.T) {
	original := Scorecard{
		Needs:  map[string]Verdict{"coding": {State: Pass, Why: "passed"}},
		Serves: []string{"coding"}, Passes: 1, UseFor: "coding",
	}
	excluded := ExcludeContamination(original, []string{"resident"})
	if original.Needs["coding"].State != Pass || len(original.Serves) != 1 {
		t.Fatalf("legacy scorecard was mutated: %+v", original)
	}
	if excluded.Needs["coding"].State != Inconclusive || len(excluded.Serves) != 0 {
		t.Fatalf("excluded scorecard retained a claim: %+v", excluded)
	}
}

// The design doc names the needs. When a label is reworded in code and not
// there, the doc quietly starts describing a tool that no longer exists --
// which is exactly what happened when "leaves tools alone when they don't
// apply" became "leaves unused tools alone" and three others changed with it.
//
// Trailing parentheticals are stripped from both sides: "(chat)" and
// "(~/.fitr/tasks)" are UI hints for the column, and prose is entitled to
// leave them out.
func TestDesignDocNamesTheSameNeedsAsTheCode(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "design.md"))
	if err != nil {
		t.Fatalf("design doc is unreadable, so nothing is checking it: %v", err)
	}
	doc := string(b)
	for key, label := range NeedLabel {
		if want := stripParenthetical(label); !strings.Contains(doc, want) {
			t.Errorf("docs/design.md does not name %s as %q (label is %q)", key, want, label)
		}
	}
}

func stripParenthetical(s string) string {
	if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
		return s[:i]
	}
	return s
}

// Every measure this package composes has to fit the column it is written
// into. Nothing enforced that, and a verb one word too long silently truncated
// a Wilson interval to "2/2 left alone..." on a real run -- dropping exactly
// the half of the number that decides whether the verdict means anything.
func TestEveryComposedMeasureFitsItsColumn(t *testing.T) {
	profile := lappy(t)
	m := good()
	// Widest realistic pools: two-digit over two-digit, and a rate whose
	// bounds both need four characters.
	m.Structured = Pool{Passes: 34, N: 40}
	m.Precision = Pool{Passes: 22, N: 30}
	m.Reasoning = Pool{Passes: 17, N: 20}
	m.ToolCalling = Pool{Passes: 41, N: 48}
	m.ToolRestraintPool = Pool{Passes: 11, N: 12}
	m.User = Pool{Passes: 13, N: 16}
	m.CodePasses, m.CodeRepeats = 10, 11
	m.RefusalKnown, m.RefusedCount = true, 2
	m.MemoryKnown, m.ResidentGB32K = true, 123.45
	m.SpeedKnown = true
	m.DecodeTPS, m.TTFT, m.PrefillTPS = 1234.56, 0.89, 5432.10
	m.IrrelevanceRan, m.IrrelevancePass = true, true
	m.WithdrawRan, m.WithdrawClean = true, true
	m.Rep.Words, m.Rep.GzipRatio = 400, 2.1

	sc := Score(m, profile)
	for _, need := range SortedNeeds(sc.Needs) {
		v, ok := sc.Needs[need]
		if !ok {
			continue
		}
		if n := len([]rune(v.Measure)); n > MeasureWidth {
			t.Errorf("%s: measure %q is %d cols, the column is %d",
				need, v.Measure, n, MeasureWidth)
		}
		if n := len([]rune(NeedLabel[need])); n > LabelWidth {
			t.Errorf("%s: label %q is %d cols, the column is %d",
				need, NeedLabel[need], n, LabelWidth)
		}
	}
}

func TestRoundHandlesOverflowAndNonFinite(t *testing.T) {
	if got := round(1e25, 2); math.IsNaN(got) || math.IsInf(got, 0) || got <= 0 {
		t.Fatalf("round overflowed: %v", got)
	}
	if got := round(math.NaN(), 2); got != 0 {
		t.Fatalf("round(NaN) = %v, want 0", got)
	}
}
