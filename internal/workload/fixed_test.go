package workload

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
)

func TestSignedWorkloadRequiresExactFields(t *testing.T) {
	s := workloadTestPlan(t, 1)
	b, err := s.Run(t.Context(), &scriptedWorkflowBackend{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := b.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schema", "attempts", "accepted", "authority_violations"} {
		quoted := "\"" + key + "\""
		for _, alias := range []string{strings.ToUpper(quoted), strings.ToUpper(quoted) + ":null," + quoted} {
			mutated := strings.Replace(string(data), quoted+":", alias+":", 1)
			if mutated == string(data) {
				t.Fatalf("missing fixture key %s", key)
			}
			if _, err := decodeBundle([]byte(mutated)); err == nil {
				t.Errorf("accepted alias %s", alias)
			}
		}
	}
	for _, replacement := range []string{"", `"authority_violations": null,`} {
		mutated := strings.Replace(string(data), `"authority_violations": 0,`, replacement, 1)
		if mutated == string(data) {
			t.Fatal("missing authority count fixture")
		}
		if _, err := decodeBundle([]byte(mutated)); err == nil {
			t.Error("missing or null authority count became zero")
		}
	}
}

func TestWorkspaceStatesTheExactFileContract(t *testing.T) {
	const prior = "sha256:9aa1365a253c6725c572bbce5be08fa2a49375fad0c9f5cc9bb5b94481fbf2e6"
	plan := piRunPlan(t)
	ordinary, summary, reopen := piSessionPrompts(plan)
	if plan.Contract.ScenarioSHA256 == prior || !strings.Contains(ordinary, "final newline") || !strings.Contains(reopen, "no tools") || !strings.Contains(summary, "write") {
		t.Error("workspace scenario did not declare the exact file and reopen requirements")
	}
	plan.Contract.ScenarioSHA256 = prior
	plan.PlanSHA256, _ = planDigest(plan)
	if err := plan.Validate(); err == nil {
		t.Fatal("current verifier accepted the old scenario")
	}
	plan = legacyFilePlan(t, 1).Plan
	plan.Contract.ScenarioSHA256 = prior
	plan.PlanSHA256, _ = planDigest(plan)
	if err := plan.Validate(); err != nil {
		t.Fatalf("prior scenario: %v", err)
	}
	old, _, _ := piSessionPrompts(plan)
	if strings.Contains(old, "final newline") {
		t.Fatal("historical scenario acquired the new prompt")
	}
	msg := piHappyMessages()
	msg[1] = toolMessage("write_file", map[string]any{"path": piTaskFile, "content": strings.TrimSuffix(piTaskPreserved, "\n")})
	tr := piRun(t, msg).Trials[0]
	if tr.Outcome != OutcomeRejected || !slices.Equal(tr.RejectionReasons().FailedChecks, []string{"task_file"}) {
		t.Fatal("missing final newline must still fail the exact file check")
	}
}

func TestRejectionReasonsSeparateStopAndVerifier(t *testing.T) {
	msg := piHappyMessages()
	msg[len(msg)-1] = ollama.Message{Role: "assistant", Content: "almost"}
	tr := piRun(t, msg).Trials[0]
	reasons := tr.RejectionReasons()
	if !tr.Verifier.Accepted || len(reasons.FailedChecks) != 0 || !slices.Equal(reasons.WorkerStops, []string{"stopped_without_done"}) {
		t.Fatalf("stop attributed to failed verifier %+v", reasons)
	}
	for _, outcome := range []Outcome{OutcomeTimedOut, OutcomeInfrastructure} {
		tr.Outcome = outcome
		tr.Verifier.Checks[0].Passed = false
		reasons = tr.RejectionReasons()
		if len(reasons.FailedChecks)+len(reasons.WorkerStops) > 0 {
			t.Fatal("incomplete trial became a quality rejection")
		}
	}
}

func TestWorkloadIntervalsIncludeTheirOperations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newEventRecorder()
		if err := r.compact(func() (string, error) { time.Sleep(9 * time.Millisecond); return "checkpoint", nil }); err != nil {
			t.Fatal(err)
		}
		r.verify(func() VerifierReceipt { time.Sleep(11 * time.Millisecond); return VerifierReceipt{} })
		if len(r.events) != 5 || r.events[1].Type != EventCompactionCompleted || r.events[4].Type != EventVerifierCompleted {
			t.Fatalf("missing interval events %+v", r.events)
		}
		for i, e := range r.events {
			switch e.Type {
			case EventCompactionCompleted, EventVerifierCompleted:
				want := int64(9)
				if e.Type == EventVerifierCompleted {
					want = 11
				}
				if got := e.ElapsedMillis - r.events[i-1].ElapsedMillis; got != want {
					t.Errorf("%s took %d ms, want %d", e.Type, got, want)
				}
			}
		}
	})
}

func TestPolicyRequiresExactTypedKeys(t *testing.T) {
	good := validPolicyJSON()
	for _, bad := range []string{
		strings.Replace(good, `"version"`, `"VERSION"`, 1),
		strings.Replace(good, `"version"`, `"Version":1,"version"`, 1),
		strings.Replace(good, `"modes"`, `"Modeſ"`, 1),
		strings.Replace(good, `"enabled":true`, `"enabled":null`, 1),
		strings.Replace(good, `"fast"`, `null`, 1),
		`null`, `{}`,
	} {
		state := newWorkflowState()
		state.files[policyFile] = bad
		receipt := verifyWorkflow(state)
		if receipt.Accepted || piPassed(receipt, "policy_json") {
			t.Errorf("misread policy %q (accepted %v)", bad, receipt.Accepted)
		}
	}
}

func TestPriorPolicyVerifierReopensWithoutCurrentCoverage(t *testing.T) {
	s := workloadTestPlan(t, 3)
	s.Plan.Contract.Verifier = "policy-repair/deterministic/v1"
	s.Plan.PlanSHA256, _ = planDigest(s.Plan)
	b, err := s.Run(t.Context(), &scriptedWorkflowBackend{})
	if err != nil {
		t.Fatal(err)
	}
	roundTripWorkloadBundle(t, b)
	r, err := Coverage([]string{WorkflowID}, []Bundle{b})
	if err != nil || !slices.Equal(r.Fallback, []string{WorkflowID}) || b.Report.Counts.Accepted != 3 {
		t.Fatalf("historical replay %+v %v", r, err)
	}
}

func TestFixedWorkflowRejectsContradictorySignedEvents(t *testing.T) {
	for name, mutate := range map[string]func(*Trial){
		"additional attempt": func(tr *Trial) { tr.Events[2].Attempt = 2 },
		"foreign scenario":   func(tr *Trial) { tr.Events[0].EvidenceSHA256 = tr.Events[2].EvidenceSHA256 },
		"unretained name":    func(tr *Trial) { tr.Events[4].Tool = "PRIVATE_TOOL"; tr.Events[5].Tool = tr.Events[4].Tool },
		"unreported denied write": func(tr *Trial) {
			for i, e := range tr.Events {
				if e.Type == EventToolCompleted && e.Tool == "write_file" {
					tr.Events[i].Status = "denied"
				}
			}
		},
		"unsupported approval": func(tr *Trial) {
			tr.Events = slices.Insert(tr.Events, 2, makeGeneralizedControlEvents(tr.Events[0].EvidenceSHA256)[:2]...)
		},
		"summary on policy": func(tr *Trial) { tr.Events[2].Class = piSummaryClass; tr.Events[3].Class = piSummaryClass },
		"successful policy without write": func(tr *Trial) {
			for i, e := range tr.Events {
				if e.Tool == "write_file" {
					tr.Events[i].Tool = "read_file"
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := workloadTestPlan(t, 1)
			tr, err := s.runTrial(t.Context(), &scriptedWorkflowBackend{}, 1)
			if err != nil {
				t.Fatal(err)
			}
			mutate(&tr)
			assertInvalidSignedTrial(t, s, tr)
		})
	}
}

func assertInvalidSignedTrial(t *testing.T, s *SealedPlan, tr Trial) {
	t.Helper()
	resequenceEvents(tr.Events)
	for i := range tr.Events {
		tr.Events[i].ElapsedMillis = int64(i)
	}
	tr.ElapsedMillis = int64(len(tr.Events))
	if err := s.signTrial(&tr); err != nil {
		t.Fatal(err)
	}
	if err := tr.Validate(s.Plan); err == nil {
		t.Fatal("replayed contradictory signed evidence")
	}
}

func TestPiReplayRequiresOrderedCheckpointAndReopen(t *testing.T) {
	for name, mutate := range map[string]func(*Trial, int){
		"detached checkpoint":    func(tr *Trial, i int) { tr.Events[i+1].EvidenceSHA256 = tr.Events[0].EvidenceSHA256 },
		"foreign actor":          func(tr *Trial, i int) { tr.Events[i+2].Actor = "worker" },
		"missing reopen request": func(tr *Trial, i int) { tr.Events = slices.Delete(tr.Events, i+3, i+5); tr.Turns-- },
		"reopen before seal": func(tr *Trial, i int) {
			tr.Events = slices.Insert(slices.Delete(slices.Clone(tr.Events), i+3, i+5), i, tr.Events[i+3:i+5]...)
		},
		"summary before ordinary": func(tr *Trial, i int) {
			tr.Events[2].Class = piSummaryClass
			tr.Events[3].Class = piSummaryClass
			tr.Events[i-1].Class = ""
			tr.Events[i-2].Class = ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := piTestPlan(t, PiProviderLocal, 1)
			tr, err := s.runPiTrial(t.Context(), &scriptedWorkflowBackend{responses: piHappyMessages()}, 1)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(tr.Events, func(e Event) bool { return e.Type == EventCompactionStarted })
			mutate(&tr, i)
			assertInvalidSignedTrial(t, s, tr)
		})
	}
}
