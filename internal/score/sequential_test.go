package score

import (
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/stats"
)

func seqTestProfile() device.Profile {
	return device.Profile{
		Name: "default",
		Gates: map[string]device.Gate{
			"structured_output":     {"pass_rate_min": 0.75},
			"instruction_precision": {"pass_rate_min": 0.70},
			"tool_calling":          {"pass_rate_min": 0.70},
			"tool_restraint":        {"pass_rate_min": 0.70},
			"user_tasks":            {"pass_rate_min": 0.75},
		},
	}
}

func seqTestSchedule() stats.SequentialSchedule {
	return stats.SequentialSchedule{
		Schema:    stats.SequentialScheduleSchema,
		MaxRounds: 40,
		Needs: []stats.NeedDesign{
			{Need: "structured_output", Gate: "3/4", Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t1"}}, {Family: "f2", TaskIDs: []string{"t2"}}}},
			{Need: "instruction_precision", Gate: "7/10", Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t3"}}, {Family: "f2", TaskIDs: []string{"t4"}}}},
			{Need: "tool_calling", Gate: "7/10", Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t5"}}, {Family: "f2", TaskIDs: []string{"t6"}}}},
			{Need: "tool_restraint", Gate: "7/10", Families: []stats.FamilyDesign{{Family: "f1", TaskIDs: []string{"t7"}}, {Family: "f2", TaskIDs: []string{"t8"}}}},
			{Need: "user_tasks", Gate: "3/4", Families: []stats.FamilyDesign{{Family: "only", TaskIDs: []string{"u1"}}}},
		},
	}
}

func TestScoreSequentialDecisionsAndGuards(t *testing.T) {
	sched := seqTestSchedule()
	comp := stats.SequentialCompletion{
		Schema: stats.SequentialCompletionSchema,
		Needs: []stats.NeedCompletion{
			{
				Need: "structured_output", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionAboveGate,
				StopReason: "upper_crossing", FirstCrossingRound: 24, RoundsExecuted: 24,
				OutcomeCounts: stats.OutcomeCounts{Pass: 48, Fail: 0}, FinalEPlus: "4123456789/100000000", FinalEMinus: "1/1000",
			},
			{
				Need: "instruction_precision", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionBelowGate,
				StopReason: "lower_crossing", FirstCrossingRound: 6, RoundsExecuted: 6,
				OutcomeCounts: stats.OutcomeCounts{Pass: 0, Fail: 12}, FinalEPlus: "1/100", FinalEMinus: "45",
			},
			{
				Need: "tool_calling", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionInconclusive,
				StopReason: "family_below_gate:f2", FirstCrossingRound: 7, RoundsExecuted: 7,
				OutcomeCounts: stats.OutcomeCounts{Pass: 7, Fail: 7}, FinalEPlus: "1/2", FinalEMinus: "3/2",
				FlaggedFamilies: []string{"f2"},
			},
			{
				Need: "tool_restraint", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionUnscorable,
				StopReason: "unscorable_outcome", RoundsExecuted: 2,
				OutcomeCounts: stats.OutcomeCounts{Pass: 2, Skip: 2}, FinalEPlus: "1", FinalEMinus: "1",
			},
			{
				Need: "user_tasks", Scope: stats.ScopeWithinFamily, Decision: stats.DecisionAboveGate,
				StopReason: "upper_crossing", FirstCrossingRound: 24, RoundsExecuted: 24,
				OutcomeCounts: stats.OutcomeCounts{Pass: 24}, FinalEPlus: "42", FinalEMinus: "1/50",
			},
		},
	}

	sc := ScoreSequential(Measured{Model: "m"}, sched, comp, seqTestProfile())

	wantStates := map[string]State{
		"structured_output":     Pass,
		"instruction_precision": Fail,
		"tool_calling":          Inconclusive,
		"tool_restraint":        Inconclusive,
		"user_tasks":            Inconclusive,
	}
	for need, want := range wantStates {
		v := sc.Needs[need]
		if v.State != want {
			t.Fatalf("%s state = %s, want %s (why=%q)", need, v.State, want, v.Why)
		}
		if strings.Contains(v.Measure, "[") {
			t.Fatalf("%s measure %q unexpectedly contains fixed Wilson interval", need, v.Measure)
		}
		if len(v.Measure) > MeasureWidth {
			t.Fatalf("%s measure %q exceeds MeasureWidth %d", need, v.Measure, MeasureWidth)
		}
	}
	if !strings.Contains(sc.Needs["tool_calling"].Note, "f2") {
		t.Fatalf("tool_calling note missing flagged family: %q", sc.Needs["tool_calling"].Note)
	}
	if !strings.Contains(sc.Needs["user_tasks"].Note, "within-family") {
		t.Fatalf("user_tasks note missing within-family caveat: %q", sc.Needs["user_tasks"].Note)
	}
}

func specialDispositionsCompletion() stats.SequentialCompletion {
	return stats.SequentialCompletion{
		Schema: stats.SequentialCompletionSchema,
		Needs: []stats.NeedCompletion{
			{
				Need: "structured_output", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionProtocolConflict,
				StopReason: "double_crossing", FirstCrossingRound: 3, RoundsExecuted: 3,
				OutcomeCounts: stats.OutcomeCounts{Pass: 3, Fail: 3}, FinalEPlus: "40", FinalEMinus: "40",
			},
			{
				Need: "instruction_precision", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionInconclusive,
				StopReason: "max_rounds_reached", RoundsExecuted: 40,
				OutcomeCounts: stats.OutcomeCounts{Pass: 56, Fail: 24}, FinalEPlus: "2", FinalEMinus: "3/2",
			},
			{
				Need: "tool_calling", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionAboveGate,
				StopReason: "upper_crossing", FirstCrossingRound: 20, RoundsExecuted: 20,
				OutcomeCounts: stats.OutcomeCounts{Pass: 40}, FinalEPlus: "41", FinalEMinus: "1/50",
			},
			{
				Need: "tool_restraint", Scope: stats.ScopeCrossFamily, Decision: stats.DecisionAboveGate,
				StopReason: "upper_crossing", FirstCrossingRound: 20, RoundsExecuted: 20,
				OutcomeCounts: stats.OutcomeCounts{Pass: 40}, FinalEPlus: "41", FinalEMinus: "1/50",
			},
			{
				Need: "user_tasks", Scope: stats.ScopeWithinFamily, Decision: stats.DecisionBelowGate,
				StopReason: "lower_crossing", FirstCrossingRound: 5, RoundsExecuted: 5,
				OutcomeCounts: stats.OutcomeCounts{Fail: 5}, FinalEPlus: "1/10", FinalEMinus: "41",
			},
		},
	}
}

func TestScoreSequentialSpecialDispositionsAndContamination(t *testing.T) {
	sched := seqTestSchedule()
	comp := specialDispositionsCompletion()
	m := Measured{Model: "m", ToolsUnsupported: true, WithdrawRan: true, WithdrawDeadCalls: 3}
	sc := ScoreSequential(m, sched, comp, seqTestProfile())
	if sc.Needs["structured_output"].State != Inconclusive || !strings.Contains(sc.Needs["structured_output"].Note, "protocol conflict") {
		t.Fatalf("protocol conflict verdict = %+v", sc.Needs["structured_output"])
	}
	if sc.Needs["instruction_precision"].State != Inconclusive || !strings.Contains(sc.Needs["instruction_precision"].Note, "did not cross 40") {
		t.Fatalf("cap verdict = %+v", sc.Needs["instruction_precision"])
	}
	if sc.Needs["tool_calling"].State != NA || sc.Needs["tool_restraint"].State != Fail || sc.Needs["user_tasks"].State != Inconclusive {
		t.Fatalf("unexpected dispositions: calling=%s restraint=%s user=%s",
			sc.Needs["tool_calling"].State, sc.Needs["tool_restraint"].State, sc.Needs["user_tasks"].State)
	}
	m.ToolsUnsupported = false
	m.PlumbingRan, m.PlumbingHealthy = true, false
	scBlocked := ScoreSequential(m, sched, comp, seqTestProfile())
	if scBlocked.Needs["tool_calling"].State != Blocked || scBlocked.Needs["tool_restraint"].State != Blocked {
		t.Fatalf("unhealthy plumbing must block tool needs: calling=%s restraint=%s",
			scBlocked.Needs["tool_calling"].State, scBlocked.Needs["tool_restraint"].State)
	}
	scContam := ScoreSequential(Measured{Model: "m", Contamination: []string{"other:7b"}}, sched, comp, seqTestProfile())
	if scContam.Needs["tool_calling"].State != Inconclusive || len(scContam.Serves) != 0 {
		t.Fatalf("contaminated sequential scorecard did not exclude claims: %+v", scContam)
	}
}
