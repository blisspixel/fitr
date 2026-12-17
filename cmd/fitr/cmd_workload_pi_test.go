package main

import (
	"context"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/record"
	"github.com/blisspixel/fitr/internal/render"
	"github.com/blisspixel/fitr/internal/workload"
)

func TestWorkloadWorkflowFlagKeepsItsValue(t *testing.T) {
	command, code, ok := parseWorkloadCommand([]string{"model", "--workflow", "pi-workspace"})
	if !ok || code != exitOK {
		t.Fatalf("parse = ok %v code %d", ok, code)
	}
	if command.workflow != "pi-workspace" || len(command.positional) != 1 || command.positional[0] != "model" {
		t.Fatalf("command = %+v", command)
	}
}

func TestHarborIsNotAWorkload(t *testing.T) {
	code := cmdExperimentWorkload(context.Background(), []string{"--workflow", "harbor", "model"})
	if code != exitUsage {
		t.Fatalf("harbor workflow exit = %d", code)
	}
}

func TestPiWorkspaceTextProjectsTheSealedProof(t *testing.T) {
	identity, err := record.NewModelIdentity("model", "model", "fake", "fake-runtime-v1",
		integrationDigest(), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := workload.NewPlan(identity, "device-key", 1, 12, 30, 8192)
	if err != nil {
		t.Fatal(err)
	}
	pi, err := workload.NewPiPlan(identity, "device-key", 1, 30, 8192, workload.PiProviderLocal)
	if err != nil {
		t.Fatal(err)
	}
	policyText := workloadPlain(t, policy.Plan)
	piText := workloadPlain(t, pi.Plan)
	const policyProof = "deterministic assertion; retries not permitted; human wait and escalation unsupported"
	if !strings.Contains(strings.Join(strings.Fields(piText), " "), "wait for the result before writing TASK.txt") ||
		strings.Contains(policyText, "CORRECTION.txt") {
		t.Fatalf("workspace write order missing or leaked into policy output: %s", piText)
	}
	if collapsed := strings.Join(strings.Fields(policyText), " "); !strings.Contains(collapsed, policyProof) || strings.Contains(policyText, "does not launch Pi") {
		t.Fatalf("policy-repair text changed its sealed proof:\n%s", policyText)
	}
	if strings.Contains(piText, "deterministic assertion") ||
		!strings.Contains(piText, "independent verifier") ||
		!strings.Contains(piText, "forced-split-summary") ||
		!strings.Contains(piText, "this process does not launch Pi") {
		t.Fatalf("pi-workspace text restated a proof the receipt does not seal:\n%s", piText)
	}
	bare := workloadPlain(t, workload.Plan{Workflow: workload.WorkflowID, WorkflowVersion: workload.WorkflowVersion})
	if strings.Contains(bare, "proof") || strings.Contains(bare, "deterministic") {
		t.Fatalf("a plan with no contract grew a proof sentence:\n%s", bare)
	}
}

func TestWorkloadProofLabelFollowsTheSealedClass(t *testing.T) {
	cases := []struct {
		class workload.EvidenceClass
		want  string
	}{
		{workload.EvidenceDeterministic, "deterministic assertion"},
		{workload.EvidenceExternalState, "external system state"},
		{workload.EvidenceIndependent, "independent verifier"},
		{workload.EvidenceHarness, "harness state machine"},
		{workload.EvidenceHeuristic, "heuristic"},
		{workload.EvidenceModelJudged, "model judged"},
		{workload.EvidenceSelfReported, "self reported"},
		{workload.EvidenceExternalProtocol, "external protocol receipt"},
		{workload.EvidenceNone, "none"},
		{"not-a-class", "not-a-class"},
	}
	for _, tc := range cases {
		if got := workloadProofLabel(tc.class); got != tc.want {
			t.Fatalf("label(%q) = %q, want %q", tc.class, got, tc.want)
		}
	}
	undeclared := &workload.WorkflowContract{Proof: workload.EvidenceIndependent}
	if got := workloadProofText(undeclared); strings.Contains(got, "deterministic") ||
		!strings.Contains(got, "independent verifier") ||
		!strings.Contains(got, "retry policy not declared") ||
		!strings.Contains(got, "approval policy not declared") {
		t.Fatalf("undeclared policies were invented: %s", got)
	}
	other := &workload.WorkflowContract{
		Proof: workload.EvidenceExternalState, RetryPolicy: "twice", ApprovalPolicy: "human",
		ContextPolicy: "measured", CompactionPolicy: "manual",
	}
	if got := workloadProofText(other); got != "external system state; retry twice; approval human; compaction manual" {
		t.Fatalf("sealed policies = %s", got)
	}
	if got := workloadContextText(other); got != "measured; effective context is not established" {
		t.Fatalf("context = %s", got)
	}
	if got := workloadContextText(&workload.WorkflowContract{}); got != "context policy not declared; effective context is not established" {
		t.Fatalf("missing context = %s", got)
	}
}

func workloadPlain(t *testing.T, plan workload.Plan) string {
	t.Helper()
	plain, code := captureTopStdout(t, func() int {
		return renderWorkloadExperiment(workload.Bundle{Plan: plan}, "plain")
	})
	if code != exitOK {
		t.Fatalf("plain workload exit=%d output=%s", code, plain)
	}
	return plain
}

func TestWorkloadTextKeepsTheContractWithTheHeader(t *testing.T) {
	identity, err := record.NewModelIdentity("model", "model", "fake", "fake-runtime-v1",
		integrationDigest(), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	pi, err := workload.NewPiPlan(identity, "device-key", 1, 30, 8192, workload.PiProviderLocal)
	if err != nil {
		t.Fatal(err)
	}
	text := workloadPlain(t, pi.Plan)
	proofAt := strings.Index(text, "proof")
	trialsAt := strings.Index(text, "TRIALS")
	if proofAt < 0 || trialsAt < 0 || proofAt > trialsAt {
		t.Fatalf("contract was printed as trial detail:\n%s", text)
	}
	for _, line := range strings.Split(text, "\n") {
		if len([]rune(line)) > render.DefaultWidth {
			t.Errorf("line is %d cols against %d: %q", len([]rune(line)), render.DefaultWidth, line)
		}
	}
	bundle := workload.Bundle{
		Trials: []workload.Trial{
			{Index: 1, TrialID: "one", Outcome: workload.OutcomeAccepted, ElapsedMillis: 1000},
			{Index: 2, TrialID: "two", Outcome: workload.OutcomeAccepted, ElapsedMillis: 2000},
		},
		Report: workload.Report{TrialAnalysis: []workload.TrialAnalysis{
			{TrialID: "two", Timing: &workload.TrialTiming{ModelMillis: 222}},
			{TrialID: "one", Timing: &workload.TrialTiming{ModelMillis: 111}},
		}},
	}
	ordered := workloadPlain(t, bundle.Plan)
	rendered, code := captureTopStdout(t, func() int { return renderWorkloadExperiment(bundle, "plain") })
	if code != exitOK {
		t.Fatalf("timed workload exit=%d output=%s", code, rendered)
	}
	first := strings.Index(rendered, "0.111s")
	secondRow := strings.Index(rendered, "2   ")
	second := strings.Index(rendered, "0.222s")
	if first < 0 || secondRow < 0 || second < 0 || first > secondRow || secondRow > second || strings.Contains(ordered, "0.111s") {
		t.Fatalf("timing followed analysis order instead of the trial:\n%s", rendered)
	}
	if strings.Contains(rendered, "process") {
		t.Fatalf("analysis v2 grew a process row:\n%s", rendered)
	}
}

func TestWorkloadTextProjectsTheProcessObservation(t *testing.T) {
	bundle := workload.Bundle{
		Report: workload.Report{
			Schema: workload.ProcessReportSchema,
			TrialAnalysis: []workload.TrialAnalysis{{
				TrialID: "one",
				Process: &workload.ToolProcess{
					Status: "observed", Malformed: 1,
					Observations: []string{"write_file sequence 7 malformed"},
				},
			}},
		},
		Trials: []workload.Trial{{
			Index: 1, TrialID: "one", Outcome: workload.OutcomeAccepted, ElapsedMillis: 1000,
		}},
	}
	rendered, code := captureTopStdout(t, func() int { return renderWorkloadExperiment(bundle, "plain") })
	if code != exitOK {
		t.Fatalf("process workload exit=%d output=%s", code, rendered)
	}
	flat := strings.Join(strings.Fields(rendered), " ")
	if !strings.Contains(flat, "malformed 1") || !strings.Contains(flat, "write_file sequence 7 malformed") {
		t.Fatalf("text dropped the structured observation:\n%s", rendered)
	}
	processAt := strings.Index(rendered, "process")
	if processAt < 0 {
		t.Fatalf("process row missing:\n%s", rendered)
	}
	processRow := rendered[processAt:]
	if strings.Contains(processRow, "policy.json") || strings.Contains(processRow, "timeout_ms") || strings.Contains(processRow, "rejected") {
		t.Fatalf("process row relabels or exposes tool content:\n%s", processRow)
	}
	for _, line := range strings.Split(processRow, "\n") {
		if line != "" && len([]rune(line)) > render.DefaultWidth {
			t.Errorf("line is %d cols against %d: %q", len([]rune(line)), render.DefaultWidth, line)
		}
	}
	missing := bundle
	missing.Report.TrialAnalysis = []workload.TrialAnalysis{{TrialID: "one"}}
	unavailable, code := captureTopStdout(t, func() int { return renderWorkloadExperiment(missing, "plain") })
	if code != exitOK || !strings.Contains(unavailable, "unavailable") {
		t.Fatalf("missing sequence exit=%d output=%s", code, unavailable)
	}
}

func TestPinnedSessionRejectsAForeignTurnCap(t *testing.T) {
	args := []string{"model", "--workflow", "pi-workspace", "--max-turns", "4"}
	if code := cmdExperimentWorkload(context.Background(), args); code != exitUsage {
		t.Fatalf("foreign turn cap exit = %d", code)
	}
}
