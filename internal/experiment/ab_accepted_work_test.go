package experiment

import (
	"encoding/json"
	"strings"
	"testing"
)

func f64Ptr(v float64) *float64 { return &v }

func TestABCounterexampleThroughputWinRejectedWhenAcceptedWorkDegrades(t *testing.T) {
	a := ABEndpointIdentity{Label: "baseline-a", ArtifactDigest: "sha256:same-model"}
	b := ABEndpointIdentity{Label: "challenger-b", ArtifactDigest: "sha256:same-model"}
	plan, err := NewABPlan(a, b, []int{32768}, 4, 7)
	if err != nil {
		t.Fatal(err)
	}

	// Counterexample (#149): challenger B is ~35% faster on completed-only tok/s
	// across BOTH AB and BA orders, but drops incomplete/timeout generations and
	// retries, so accepted work (14/20 vs 19/20) and accepted-work/min regress.
	rounds := []ABAcceptedWorkRound{
		{
			Round: 1, Depth: 32768, Order: "AB", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.0), TotalWallSeconds: 60, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(27.0), TotalWallSeconds: 85, PlannedTasks: 5, CompletedTasks: 4, AcceptedTasks: 3, IncompleteOrTimeoutTasks: 1, RetryCount: 2, CacheState: "cold"},
		},
		{
			Round: 2, Depth: 32768, Order: "BA", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.2), TotalWallSeconds: 62, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(27.4), TotalWallSeconds: 90, PlannedTasks: 5, CompletedTasks: 4, AcceptedTasks: 4, IncompleteOrTimeoutTasks: 1, RetryCount: 1, CacheState: "cold"},
		},
		{
			Round: 3, Depth: 32768, Order: "AB", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(19.8), TotalWallSeconds: 61, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 4, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(26.9), TotalWallSeconds: 88, PlannedTasks: 5, CompletedTasks: 4, AcceptedTasks: 4, IncompleteOrTimeoutTasks: 1, RetryCount: 2, CacheState: "cold"},
		},
		{
			Round: 4, Depth: 32768, Order: "BA", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.1), TotalWallSeconds: 59, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(27.2), TotalWallSeconds: 87, PlannedTasks: 5, CompletedTasks: 3, AcceptedTasks: 3, IncompleteOrTimeoutTasks: 2, RetryCount: 2, CacheState: "cold"},
		},
	}

	rep, err := AnalyzeABAcceptedWork(plan, "sha256:pack-v1", rounds)
	if err != nil {
		t.Fatalf("AnalyzeABAcceptedWork: %v", err)
	}
	if len(rep.Comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1", len(rep.Comparisons))
	}
	c := rep.Comparisons[0]
	if c.RawThroughputVerdict != "b_higher" {
		t.Fatalf("RawThroughputVerdict = %q, want b_higher", c.RawThroughputVerdict)
	}
	if c.QualificationVerdict != "throughput_win_rejected_by_accepted_work" {
		t.Fatalf("QualificationVerdict = %q, want throughput_win_rejected_by_accepted_work (must NEVER be a clean win)", c.QualificationVerdict)
	}
	if c.RunLevelUnits != 4 || c.ArmAPlanned != 20 || c.ArmAAccepted != 19 || c.ArmBAccepted != 14 {
		t.Fatalf("denominators or run-level units wrong: %+v", c)
	}
	if c.RouteRecommendation || c.CompletedOnlyTimingNote == "" {
		t.Fatalf("expected survivorship warning and RouteRecommendation=false: %+v", c)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"arm_a_total_wall_seconds"`) || !strings.Contains(rep.Narrative, "19/20") || !strings.Contains(rep.Narrative, "14/20") {
		t.Fatalf("JSON or narrative omitted denominators/wall time:\n%s\n%s", raw, rep.Narrative)
	}
}

func TestABGenuineSpeedWinWithoutCorrectnessLossAndUnobservedTiming(t *testing.T) {
	a := ABEndpointIdentity{Label: "baseline-a", ArtifactDigest: "sha256:same-model"}
	b := ABEndpointIdentity{Label: "fast-clean-b", ArtifactDigest: "sha256:same-model"}
	plan, err := NewABPlan(a, b, []int{32768}, 4, 7)
	if err != nil {
		t.Fatal(err)
	}

	// Control: genuine speed win with zero correctness loss, zero extra retries, lower wall time.
	cleanWin := []ABAcceptedWorkRound{
		{Round: 1, Depth: 32768, Order: "AB", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.0), TotalWallSeconds: 60, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(25.1), TotalWallSeconds: 48, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"}},
		{Round: 2, Depth: 32768, Order: "BA", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.1), TotalWallSeconds: 60, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(25.3), TotalWallSeconds: 47, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"}},
		{Round: 3, Depth: 32768, Order: "AB", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(19.9), TotalWallSeconds: 61, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(25.0), TotalWallSeconds: 49, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"}},
		{Round: 4, Depth: 32768, Order: "BA", OtherEndpointIdle: true,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(20.0), TotalWallSeconds: 59, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(25.2), TotalWallSeconds: 48, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"}},
	}
	rep, err := AnalyzeABAcceptedWork(plan, "sha256:pack-v1", cleanWin)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Comparisons[0].QualificationVerdict != "clean_win_b" || rep.Comparisons[0].RouteRecommendation {
		t.Fatalf("clean win control = %+v, want clean_win_b with RouteRecommendation=false", rep.Comparisons[0])
	}

	// Unobserved timing must stay inconclusive, never imputed as zero.
	cleanWin[0].ArmB.CompletedTokensPerSec = nil
	unobs, err := AnalyzeABAcceptedWork(plan, "sha256:pack-v1", cleanWin)
	if err != nil {
		t.Fatal(err)
	}
	if unobs.Comparisons[0].QualificationVerdict != "inconclusive" || unobs.Comparisons[0].ArmBUnobservedTimings != 1 {
		t.Fatalf("unobserved timing = %+v, want inconclusive with ArmBUnobservedTimings=1", unobs.Comparisons[0])
	}
}

func TestABAcceptedWorkArmAFasterOrderFlipContaminationAndValidation(t *testing.T) {
	a := ABEndpointIdentity{Label: "a", ArtifactDigest: "sha256:same"}
	b := ABEndpointIdentity{Label: "b", ArtifactDigest: "sha256:same"}
	plan, err := NewABPlan(a, b, []int{4096}, 4, 7)
	if err != nil {
		t.Fatal(err)
	}
	mkRound := func(idx int, ord string, aTps, bTps, aWall, bWall float64, aAcc, bAcc int, idle bool) ABAcceptedWorkRound {
		return ABAcceptedWorkRound{
			Round: idx, Depth: 4096, Order: ord, OtherEndpointIdle: idle,
			ArmA: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(aTps), TotalWallSeconds: aWall, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: aAcc, CacheState: "hot"},
			ArmB: ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(bTps), TotalWallSeconds: bWall, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: bAcc, CacheState: "hot"},
		}
	}

	// Arm A genuinely faster with no correctness loss -> clean_win_a.
	aClean := []ABAcceptedWorkRound{
		mkRound(1, "AB", 30.0, 22.0, 40, 55, 5, 5, true),
		mkRound(2, "BA", 30.2, 22.1, 41, 56, 5, 5, true),
		mkRound(3, "AB", 29.8, 21.9, 40, 54, 5, 5, true),
		mkRound(4, "BA", 30.1, 22.0, 39, 55, 5, 5, true),
	}
	repA, err := AnalyzeABAcceptedWork(plan, "sha256:pack", aClean)
	if err != nil || repA.Comparisons[0].QualificationVerdict != "clean_win_a" {
		t.Fatalf("clean_win_a err=%v comp=%+v", err, repA.Comparisons[0])
	}

	// Arm A faster on raw tok/s but loses on accepted work -> rejected.
	aClean[0].ArmA.AcceptedTasks = 3
	repARej, err := AnalyzeABAcceptedWork(plan, "sha256:pack", aClean)
	if err != nil || repARej.Comparisons[0].QualificationVerdict != "throughput_win_rejected_by_accepted_work" {
		t.Fatalf("rejected A win err=%v comp=%+v", err, repARej.Comparisons[0])
	}

	// Order flip -> inconclusive.
	flip := []ABAcceptedWorkRound{
		mkRound(1, "AB", 20, 28, 50, 50, 5, 5, true),
		mkRound(2, "BA", 28, 20, 50, 50, 5, 5, true),
		mkRound(3, "AB", 20, 28, 50, 50, 5, 5, true),
		mkRound(4, "BA", 28, 20, 50, 50, 5, 5, true),
	}
	repFlip, _ := AnalyzeABAcceptedWork(plan, "sha256:pack", flip)
	if repFlip.Comparisons[0].QualificationVerdict != "inconclusive" || !repFlip.Comparisons[0].OrderSignFlipped {
		t.Fatalf("order flip = %+v, want inconclusive with OrderSignFlipped", repFlip.Comparisons[0])
	}

	// Cross-endpoint interference -> contaminated.
	flip[0].OtherEndpointIdle = false
	repContam, _ := AnalyzeABAcceptedWork(plan, "sha256:pack", flip)
	if repContam.Comparisons[0].QualificationVerdict != "contaminated" {
		t.Fatalf("contaminated = %+v", repContam.Comparisons[0])
	}
}

func TestABAcceptedWorkValidationErrors(t *testing.T) {
	a := ABEndpointIdentity{Label: "a", ArtifactDigest: "sha256:same"}
	b := ABEndpointIdentity{Label: "b", ArtifactDigest: "sha256:same"}
	plan, _ := NewABPlan(a, b, []int{0}, 2, 1)
	if _, err := AnalyzeABAcceptedWork(plan, "", nil); err == nil {
		t.Fatal("expected empty requestPackDigest error")
	}
	validArm := ABAcceptedWorkArm{CompletedTokensPerSec: f64Ptr(10), TotalWallSeconds: 5, PlannedTasks: 5, CompletedTasks: 5, AcceptedTasks: 5, CacheState: "cold"}
	badOrder := ABAcceptedWorkRound{Round: 1, Depth: 0, Order: "XX", ArmA: validArm, ArmB: validArm, OtherEndpointIdle: true}
	if _, err := AnalyzeABAcceptedWork(plan, "sha256:p", []ABAcceptedWorkRound{badOrder}); err == nil {
		t.Fatal("expected invalid order error")
	}
	mismatchArm := validArm
	mismatchArm.PlannedTasks = 4
	if _, err := AnalyzeABAcceptedWork(plan, "sha256:p", []ABAcceptedWorkRound{{Round: 1, Depth: 0, Order: "AB", ArmA: validArm, ArmB: mismatchArm, OtherEndpointIdle: true}}); err == nil {
		t.Fatal("expected frozen planned-task mismatch error")
	}
	badCache := validArm
	badCache.CacheState = "bogus"
	if _, err := AnalyzeABAcceptedWork(plan, "sha256:p", []ABAcceptedWorkRound{{Round: 1, Depth: 0, Order: "AB", ArmA: badCache, ArmB: validArm, OtherEndpointIdle: true}}); err == nil {
		t.Fatal("expected unsupported cache_state error")
	}
	badAcc := validArm
	badAcc.AcceptedTasks = 6
	if _, err := AnalyzeABAcceptedWork(plan, "sha256:p", []ABAcceptedWorkRound{{Round: 1, Depth: 0, Order: "AB", ArmA: badAcc, ArmB: validArm, OtherEndpointIdle: true}}); err == nil {
		t.Fatal("expected accepted > completed error")
	}
}
