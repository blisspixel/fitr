package experiment

import (
	"encoding/json"
	"strings"
	"testing"
)

func reasoningPlanFixture(t *testing.T, support string) ReasoningPlan {
	t.Helper()
	tasks := make([]ReasoningTaskPlan, 6)
	for i := range tasks {
		id := "reason_" + string(rune('a'+i))
		task := ReasoningTaskPlan{
			TaskID:              id,
			Need:                "reasoning",
			Family:              id,
			PromptSHA256:        OutputDigest("prompt:" + id),
			DisabledTokenSHA256: OutputDigest("dis:" + id),
			DisabledTokenCount:  32,
		}
		if support == PromptTemplatePresent {
			task.EnabledTokenSHA256 = OutputDigest("en:" + id)
			task.EnabledTokenCount = 40
		}
		tasks[i] = task
	}
	tmplSHA := ""
	if support == PromptTemplatePresent {
		tmplSHA = OutputDigest("chat_template")
	}
	plan, err := NewReasoningPlan(ReasoningPlan{
		ExploratoryOnly:    true,
		ServerBuildSHA256:  OutputDigest("build"),
		ArtifactDigest:     OutputDigest("artifact"),
		Context:            8192,
		TemplateSupport:    support,
		TemplateSHA256:     tmplSHA,
		DisabledNumPredict: 300,
		EnabledNumPredict:  1024,
		Sampling: PromptRenderSampling{
			Temperature:   0,
			TopK:          1,
			Seed:          1,
			RepeatPenalty: 1.0,
			NumPredict:    300,
		},
		VerifierDigest: OutputDigest("verifier"),
		Seed:           7,
		Tasks:          tasks,
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestReasoningReportSeparatesStarvationAndReplays(t *testing.T) {
	plan := reasoningPlanFixture(t, PromptTemplatePresent)
	obs := make([]ReasoningObservation, 0, 2*len(plan.Tasks))
	idx := 1
	for taskIdx, task := range plan.Tasks {
		conds := []string{ReasoningConditionDisabled, ReasoningConditionEnabled}
		if task.Order == ReasoningOrderEnabledFirst {
			conds = []string{ReasoningConditionEnabled, ReasoningConditionDisabled}
		}
		for _, cond := range conds {
			o := ReasoningObservation{
				TaskID:         task.TaskID,
				Condition:      cond,
				OrderIndex:     idx,
				DecodeTPS:      35.0,
				VerifierDigest: plan.VerifierDigest,
				Outcome:        "pass",
			}
			if cond == ReasoningConditionDisabled {
				o.PredictedTokens = 25 + taskIdx
			} else {
				o.PredictedTokens = 1024
				o.Outcome = "fail"
				o.Truncated = true
				o.ReasoningDisposition = "unclosed_thinking_trace"
				o.ThinkingChars = 4096
				o.Reason = "budget exhausted inside think"
			}
			obs = append(obs, o)
			idx++
		}
	}
	rep, err := NewReasoningReport(plan, obs)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != ReasoningStatusCompleted || rep.Paired == nil ||
		rep.Disabled.Passed != 6 || rep.Enabled.Passed != 0 ||
		rep.Paired.StarvationFlippedToFail != 6 || !rep.Paired.McNemarSeparable ||
		rep.Paired.TokenDeltaCrossover == nil || rep.Paired.TokenDeltaHodgesLehmannDelta == nil ||
		!rep.Paired.TokenDeltaPermutationSep {
		t.Fatalf("unexpected reasoning report summary: %+v", rep)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := ReplayReasoningReport(raw)
	if err != nil || replayed.Plan.PlanSHA256 != rep.Plan.PlanSHA256 {
		t.Fatalf("ReplayReasoningReport failed: err=%v", err)
	}
	tampered := strings.Replace(string(raw), `"starvation_flipped_to_fail":6`, `"starvation_flipped_to_fail":0`, 1)
	if _, err := ReplayReasoningReport([]byte(tampered)); err == nil {
		t.Fatal("tampered reasoning summary accepted")
	}
	badDisp := strings.Replace(string(raw), `"unclosed_thinking_trace"`, `"invented_disposition"`, 1)
	if _, err := ReplayReasoningReport([]byte(badDisp)); err == nil {
		t.Fatal("unsupported reasoning_disposition accepted")
	}
}

func TestReasoningReportUnsupportedTemplateFailsClosed(t *testing.T) {
	plan := reasoningPlanFixture(t, PromptTemplateMissing)
	rep, err := NewReasoningReport(plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != ReasoningStatusUnsupported || len(rep.Observations) != 0 {
		t.Fatalf("expected capability_unsupported with 0 observations, got %+v", rep)
	}
	if _, err := NewReasoningReport(plan, []ReasoningObservation{{TaskID: "reason_a"}}); err == nil {
		t.Fatal("missing template plan accepted non-empty observations")
	}
}

func FuzzReplayReasoningReport(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"schema":"fitr.experiment.reasoning.report.v1"}`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ReplayReasoningReport(data)
	})
}
