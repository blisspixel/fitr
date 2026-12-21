package experiment

import (
	"encoding/json"
	"strings"
	"testing"
)

func samplePromptRenderPlan(t *testing.T, templateSupport string, seed uint64) PromptRenderPlan {
	t.Helper()
	d := strings.Repeat("a", 64)
	plan := PromptRenderPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: "sha256:" + d,
		ArtifactDigest:    "sha256:" + strings.Repeat("b", 64),
		Context:           8192,
		Thinking:          PromptThinkingDisabled,
		TemplateSupport:   templateSupport,
		Sampling: PromptRenderSampling{
			Temperature: 0, TopK: 1, Seed: 42, RepeatPenalty: 1.0, NumPredict: 700,
		},
		VerifierDigest: "sha256:" + strings.Repeat("c", 64),
		Seed:           seed,
		Tasks: []PromptRenderTaskPlan{
			{
				TaskID:           "code_write",
				PromptSHA256:     OutputDigest("p1"),
				PlainTokenSHA256: SealTokensSHA256([]int{1, 2, 3}),
				PlainTokenCount:  3,
			},
			{
				TaskID:           "code_fix",
				PromptSHA256:     OutputDigest("p2"),
				PlainTokenSHA256: SealTokensSHA256([]int{4, 5, 6, 7}),
				PlainTokenCount:  4,
			},
		},
	}
	if templateSupport == PromptTemplatePresent {
		plan.TemplateSHA256 = "sha256:" + strings.Repeat("d", 64)
		plan.Tasks[0].ChatTokenSHA256 = SealTokensSHA256([]int{10, 11, 12, 13})
		plan.Tasks[0].ChatTokenCount = 4
		plan.Tasks[1].ChatTokenSHA256 = SealTokensSHA256([]int{14, 15, 16, 17, 18})
		plan.Tasks[1].ChatTokenCount = 5
	}
	sealed, err := NewPromptRenderPlan(plan)
	if err != nil {
		t.Fatalf("NewPromptRenderPlan: %v", err)
	}
	return sealed
}

func TestPromptRenderPlanCounterbalancesAndReplaysCleanly(t *testing.T) {
	plan := samplePromptRenderPlan(t, PromptTemplatePresent, 11)
	if plan.Tasks[0].Order == plan.Tasks[1].Order {
		t.Fatalf("2-task counterbalanced orders were identical: %+v", plan.Tasks)
	}
	obs := make([]PromptRenderObservation, 0, 4)
	idx := 1
	for _, task := range plan.Tasks {
		for slot := range 2 {
			cond := expectedCellCondition(task.Order, slot)
			pt := task.PlainTokenCount
			outcome, stop, exhausted, pred := "fail", "limit", true, 700
			if cond == PromptConditionChat {
				pt = task.ChatTokenCount
				outcome, stop, exhausted, pred = "pass", "eos", false, 180
			}
			obs = append(obs, PromptRenderObservation{
				TaskID:                task.TaskID,
				Condition:             cond,
				OrderIndex:            idx,
				PromptTokens:          pt,
				PredictedTokens:       pred,
				CacheKnown:            true,
				CachedTokens:          0,
				Truncated:             false,
				StopType:              stop,
				OutputBudgetExhausted: exhausted,
				Outcome:               outcome,
				VerifierDigest:        plan.VerifierDigest,
			})
			idx++
		}
	}
	rep, err := AnalyzePromptRender(plan, obs)
	if err != nil {
		t.Fatalf("AnalyzePromptRender: %v", err)
	}
	if rep.PreferredMode != "unresolved_exploratory" || rep.Plain.Failed != 2 ||
		rep.Plain.OutputLimitExhausted != 2 || rep.ChatTemplate.Passed != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReplayPromptRender(raw); err != nil {
		t.Fatalf("ReplayPromptRender: %v", err)
	}
	// Tampering summary or contaminated cache must reject on replay.
	rep.ChatTemplate.Passed = 1
	bad, _ := json.Marshal(rep)
	if _, err := ReplayPromptRender(bad); err == nil {
		t.Fatal("replay accepted tampered summary")
	}
}

func TestPromptRenderCacheContaminationAndMissingTemplate(t *testing.T) {
	plan := samplePromptRenderPlan(t, PromptTemplateMissing, 4)
	obs := []PromptRenderObservation{
		{
			TaskID: plan.Tasks[0].TaskID, Condition: expectedCellCondition(plan.Tasks[0].Order, 0),
			OrderIndex: 1, PromptTokens: 3, PredictedTokens: 50, CacheKnown: true, CachedTokens: 1,
			StopType: "eos", Outcome: "pass", VerifierDigest: plan.VerifierDigest,
		},
		{
			TaskID: plan.Tasks[0].TaskID, Condition: expectedCellCondition(plan.Tasks[0].Order, 1),
			OrderIndex: 2, PromptTokens: 4, PredictedTokens: 50, CacheKnown: true, CachedTokens: 0,
			StopType: "eos", Outcome: "pass", VerifierDigest: plan.VerifierDigest,
		},
		{
			TaskID: plan.Tasks[1].TaskID, Condition: expectedCellCondition(plan.Tasks[1].Order, 0),
			OrderIndex: 3, PromptTokens: 4, PredictedTokens: 50, CacheKnown: true, CachedTokens: 0,
			StopType: "eos", Outcome: "inconclusive", VerifierDigest: plan.VerifierDigest,
		},
		{
			TaskID: plan.Tasks[1].TaskID, Condition: expectedCellCondition(plan.Tasks[1].Order, 1),
			OrderIndex: 4, PromptTokens: 3, PredictedTokens: 50, CacheKnown: true, CachedTokens: 0,
			StopType: "eos", Outcome: "pass", VerifierDigest: plan.VerifierDigest,
		},
	}
	// Fix unavailable chat observations regardless of order.
	for i := range obs {
		if obs[i].Condition == PromptConditionChat {
			obs[i].PromptTokens, obs[i].PredictedTokens = 0, 0
			obs[i].CacheKnown, obs[i].CachedTokens = false, 0
			obs[i].StopType, obs[i].Outcome = "none", "unavailable"
			obs[i].Reason = "template_unsupported"
		} else {
			if obs[i].TaskID == "code_write" {
				obs[i].PromptTokens, obs[i].CachedTokens, obs[i].Outcome = 3, 1, "pass"
			} else {
				obs[i].PromptTokens, obs[i].CachedTokens, obs[i].Outcome = 4, 0, "inconclusive"
			}
		}
	}
	rep, err := AnalyzePromptRender(plan, obs)
	if err != nil {
		t.Fatalf("AnalyzePromptRender missing template: %v", err)
	}
	if rep.Plain.Passed != 0 || rep.Plain.CacheContaminated != 1 || rep.Plain.Inconclusive != 2 ||
		rep.ChatTemplate.Unavailable != 2 || rep.ChatTemplate.Failed != 0 {
		t.Fatalf("contamination or unavailable leaked into pass/fail: %+v", rep)
	}
}

func FuzzDecodePromptRenderReport(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.experiment.prompt-render.report.v1"}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		rep, err := ReplayPromptRender(data)
		if err == nil {
			if rep.Schema != PromptRenderReportSchema || rep.PreferredMode != "unresolved_exploratory" || !rep.Plan.ExploratoryOnly {
				t.Fatalf("invalid replayed report: %+v", rep)
			}
		}
	})
}
