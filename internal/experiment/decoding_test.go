package experiment

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func sampleDecodingPlan(t *testing.T, count int, grammarSupport string, seed uint64) DecodingPlan {
	t.Helper()
	tasks := make([]DecodingTaskPlan, count)
	for i := range count {
		tasks[i] = DecodingTaskPlan{
			TaskID:       fmt.Sprintf("schema_task_%02d", i+1),
			PromptSHA256: OutputDigest(fmt.Sprintf("prompt-%d", i)),
			SchemaSHA256: OutputDigest(fmt.Sprintf("schema-%d", i)),
		}
	}
	plan := DecodingPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: "sha256:" + strings.Repeat("a", 64),
		ArtifactDigest:    "sha256:" + strings.Repeat("b", 64),
		Context:           8192,
		GrammarSupport:    grammarSupport,
		Sampling: PromptRenderSampling{
			Temperature: 0, TopK: 1, Seed: 42, RepeatPenalty: 1.0, NumPredict: 256,
		},
		VerifierDigest: "sha256:" + strings.Repeat("c", 64),
		Seed:           seed,
		Tasks:          tasks,
	}
	sealed, err := NewDecodingPlan(plan)
	if err != nil {
		t.Fatalf("NewDecodingPlan: %v", err)
	}
	return sealed
}

func TestDecodingSyntaxRepairDoesNotMaskSemanticCorruption(t *testing.T) {
	plan := sampleDecodingPlan(t, 8, GrammarSupportSupported, 7)
	obs := make([]DecodingObservation, 0, 16)
	idx := 1
	for i, task := range plan.Tasks {
		for slot := range 2 {
			cond := expectedDecodingCondition(task.Order, slot)
			tps := 50.0 + float64(slot)*(-2.0) // small period drift (-2 on second call)
			syntax, semantic, outcome := false, false, "fail"
			if cond == DecodingConditionConstrained {
				syntax = true
				tps -= 5.0 // genuine -5.0 tok/s grammar overhead
				if i < 2 {
					semantic, outcome = true, "pass"
				}
			} else if i < 2 {
				syntax, semantic, outcome = true, true, "pass"
			}
			obs = append(obs, DecodingObservation{
				TaskID:         task.TaskID,
				Condition:      cond,
				OrderIndex:     idx,
				SyntaxValid:    syntax,
				SemanticPass:   semantic,
				DecodeTPS:      tps,
				Outcome:        outcome,
				VerifierDigest: plan.VerifierDigest,
			})
			idx++
		}
	}
	rep, err := NewDecodingReport(plan, obs)
	if err != nil {
		t.Fatalf("NewDecodingReport: %v", err)
	}
	if rep.Paired == nil || rep.Paired.SyntaxRepairedButSemanticallyWrong != 6 ||
		!rep.Paired.SyntaxMcNemarSeparable || rep.Paired.SemanticMcNemarSeparable {
		t.Fatalf("syntax/semantic separation broken: %+v", rep.Paired)
	}
	if rep.Paired.DecodeCrossover == nil || !rep.Paired.DecodePermutationSeparable ||
		math.Abs(rep.Paired.DecodeCrossover.TreatmentEstimate-(-5.0)) > 1e-6 ||
		math.Abs(*rep.Paired.DecodeHodgesLehmann-(-5.0)) > 1e-6 {
		t.Fatalf("decode crossover/permutation/hodges wrong: %+v", rep.Paired)
	}
	if !strings.Contains(rep.Summary, "never proves semantic accuracy") {
		t.Fatalf("summary failed to warn against masked semantic failure: %s", rep.Summary)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReplayDecodingReport(raw); err != nil {
		t.Fatalf("ReplayDecodingReport: %v", err)
	}
}

func TestDecodingFailClosedWhenGrammarUnsupported(t *testing.T) {
	plan := sampleDecodingPlan(t, 2, GrammarSupportUnsupported, 3)
	rep, err := NewDecodingReport(plan, nil)
	if err != nil || rep.Status != DecodingStatusUnsupported || rep.Paired != nil {
		t.Fatalf("empty unsupported report got (%+v, %v)", rep, err)
	}
	badObs := []DecodingObservation{{
		TaskID: plan.Tasks[0].TaskID, Condition: DecodingConditionConstrained, OrderIndex: 1,
		SyntaxValid: true, SemanticPass: false, Outcome: "fail", VerifierDigest: plan.VerifierDigest,
	}}
	if _, err := NewDecodingReport(plan, badObs); err == nil {
		t.Fatal("accepted constrained observations on grammar-unsupported endpoint")
	}
}

func TestDecodingReplayRejectsTamperingAndInvalidMetrics(t *testing.T) {
	plan := sampleDecodingPlan(t, 2, GrammarSupportSupported, 5)
	obs := make([]DecodingObservation, 0, 4)
	idx := 1
	for i, task := range plan.Tasks {
		for slot := range 2 {
			cond := expectedDecodingCondition(task.Order, slot)
			syntax, semantic, outcome, tps := false, false, "fail", 40.0
			if i == 0 || cond == DecodingConditionConstrained {
				syntax = true
			}
			if i == 0 {
				semantic, outcome = true, "pass"
			}
			if cond == DecodingConditionConstrained {
				tps = 38.0
			}
			obs = append(obs, DecodingObservation{
				TaskID: task.TaskID, Condition: cond, OrderIndex: idx,
				SyntaxValid: syntax, SemanticPass: semantic, DecodeTPS: tps,
				Outcome: outcome, VerifierDigest: plan.VerifierDigest,
			})
			idx++
		}
	}
	rep, err := NewDecodingReport(plan, obs)
	if err != nil {
		t.Fatal(err)
	}
	pairedCopy := *rep.Paired
	pairedCopy.SyntaxRepairedButSemanticallyWrong = 0
	tampered := rep
	tampered.Paired = &pairedCopy
	rawTampered, _ := json.Marshal(tampered)
	if _, err := ReplayDecodingReport(rawTampered); err == nil {
		t.Fatal("replay accepted tampered paired summary")
	}
	rawValid, _ := json.Marshal(rep)
	dup := strings.Replace(string(rawValid), `"status":"completed"`, `"status":"completed","status":"tampered"`, 1)
	if _, err := ReplayDecodingReport([]byte(dup)); err == nil {
		t.Fatal("replay accepted duplicate JSON key")
	}
	obsBad := append([]DecodingObservation(nil), obs...)
	obsBad[0].DecodeTPS = math.NaN()
	if _, err := NewDecodingReport(plan, obsBad); err == nil {
		t.Fatal("accepted NaN decode_tps")
	}
	obsBad[0].DecodeTPS = 40
	obsBad[0].SyntaxValid = false
	obsBad[0].SemanticPass = true
	if _, err := NewDecodingReport(plan, obsBad); err == nil {
		t.Fatal("accepted semantic pass with invalid syntax")
	}
}

func FuzzReplayDecodingReport(f *testing.F) {
	plan, err := NewDecodingPlan(DecodingPlan{
		ExploratoryOnly:   true,
		ServerBuildSHA256: "sha256:" + strings.Repeat("a", 64),
		ArtifactDigest:    "sha256:" + strings.Repeat("b", 64),
		Context:           8192,
		GrammarSupport:    GrammarSupportUnsupported,
		Sampling:          PromptRenderSampling{Temperature: 0, TopK: 1, Seed: 42, RepeatPenalty: 1.0, NumPredict: 128},
		VerifierDigest:    "sha256:" + strings.Repeat("c", 64),
		Seed:              1,
		Tasks:             []DecodingTaskPlan{{TaskID: "t1", PromptSHA256: OutputDigest("p"), SchemaSHA256: OutputDigest("s")}},
	})
	if err == nil {
		if rep, rErr := NewDecodingReport(plan, nil); rErr == nil {
			if raw, mErr := json.Marshal(rep); mErr == nil {
				f.Add(raw)
			}
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ReplayDecodingReport(data)
	})
}

func TestDecodingObservationRejectsArbitraryDispositionAndUnsafeReason(t *testing.T) {
	plan := sampleDecodingPlan(t, 2, GrammarSupportSupported, 9)
	validObs := func() []DecodingObservation {
		out := make([]DecodingObservation, 0, 4)
		idx := 1
		for _, task := range plan.Tasks {
			for slot := range 2 {
				out = append(out, DecodingObservation{
					TaskID: task.TaskID, Condition: expectedDecodingCondition(task.Order, slot),
					OrderIndex: idx, SyntaxValid: true, SemanticPass: false, DecodeTPS: 40,
					Outcome: "fail", VerifierDigest: plan.VerifierDigest,
				})
				idx++
			}
		}
		return out
	}

	obsBadDisp := validObs()
	obsBadDisp[0].ReasoningDisposition = "arbitrary_tag"
	if _, err := NewDecodingReport(plan, obsBadDisp); err == nil {
		t.Fatal("accepted arbitrary reasoning_disposition")
	}
	obsBadReason := validObs()
	obsBadReason[0].Reason = "line1\nline2"
	if _, err := NewDecodingReport(plan, obsBadReason); err == nil {
		t.Fatal("accepted multiline reason")
	}
	obsLongReason := validObs()
	obsLongReason[0].Reason = strings.Repeat("x", 257)
	if _, err := NewDecodingReport(plan, obsLongReason); err == nil {
		t.Fatal("accepted oversized reason")
	}

	obsGood := validObs()
	obsGood[0].ReasoningDisposition = "thinking_budget_starvation"
	obsGood[0].Reason = "starved inside reasoning"
	rep, err := NewDecodingReport(plan, obsGood)
	if err != nil {
		t.Fatalf("valid allowlisted observation rejected: %v", err)
	}
	raw, _ := json.Marshal(rep)
	if _, err := ReplayDecodingReport(raw); err != nil {
		t.Fatalf("ReplayDecodingReport failed on allowlisted disposition: %v", err)
	}
}
