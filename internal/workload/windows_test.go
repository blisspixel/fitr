package workload

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func TestWindowScheduleAndReplay(t *testing.T) {
	s := piTestPlan(t, PiProviderLocal, 4)
	original := s.Plan.PlanSHA256
	for _, n := range []int{-1, 0, 3, 4, 5} {
		if s.SealWindows(n) == nil || s.Plan.PlanSHA256 != original {
			t.Fatalf("invalid size %d", n)
		}
	}
	if err := s.SealWindows(2); err != nil {
		t.Fatal(err)
	}
	if original == s.Plan.PlanSHA256 || s.SealWindows(1) == nil {
		t.Fatal("schedule was not sealed")
	}
	b, err := s.Run(t.Context(), &scriptedWorkflowBackend{responses: piHappyMessages()})
	if err != nil {
		t.Fatal(err)
	}
	roundTripWorkloadBundle(t, b)
	ws := b.Report.Windows
	if len(ws) != 2 || ws[0].First != 1 || ws[0].Last != 2 || ws[1].First != 3 || ws[1].Last != 4 ||
		ws[0].Counts.Accepted != 2 || ws[1].Counts.Accepted != 2 {
		t.Fatalf("windows %+v", ws)
	}
	slices.Reverse(b.Trials)
	if !slices.Equal(ws, trialWindows(b.Plan, b.Trials)) {
		t.Fatal("array order changed windows")
	}
	slices.Reverse(b.Trials)
	b.Report.Windows[0].Counts.Accepted++
	if b.Validate() == nil {
		t.Fatal("accepted forged window")
	}
	b.Report.Windows[0].Counts.Accepted--
	b.Plan.WindowTrials = 1
	if b.Validate() == nil {
		t.Fatal("accepted resegmented schedule")
	}
}

func TestWindowDispositionAndIntegrity(t *testing.T) {
	s := workloadTestPlan(t, 4)
	if err := s.SealWindows(2); err != nil {
		t.Fatal(err)
	}
	trials := []Trial{{Index: 1, Outcome: OutcomeRejected, ElapsedMillis: 7}, {Index: 2, Outcome: OutcomeInfrastructure, ElapsedMillis: 6},
		{Index: 4, Outcome: OutcomeTimedOut}, {Index: 3, Outcome: OutcomeAccepted}}
	w := trialWindows(s.Plan, trials)
	if len(w) != 2 || w[0].Counts.Rejected != 1 || w[0].Counts.InfrastructureFault != 1 || w[0].ElapsedMillis != 13 ||
		w[1].Counts.TimedOut != 1 || w[1].Counts.Accepted != 1 {
		t.Fatalf("bad dispositions %+v", w)
	}
	trials[1].Index = 1
	if trialWindows(s.Plan, trials) != nil {
		t.Fatal("duplicate index")
	}
	trials[1].Index = 2
	trials[0].ElapsedMillis = math.MaxInt64
	if trialWindows(s.Plan, trials) != nil {
		t.Fatal("overflow")
	}
	if piTestPlan(t, PiProviderFake, 4).SealWindows(2) == nil {
		t.Fatal("fake verifier earned windows")
	}
}

func TestCoverageKeepsTaskGroupsSeparate(t *testing.T) {
	groups := []string{WorkflowID, PiWorkflowID}
	p, err := workloadTestPlan(t, 3).Run(t.Context(), &scriptedWorkflowBackend{})
	if err != nil {
		t.Fatal(err)
	}
	pi, err := piTestPlan(t, PiProviderLocal, 3).Run(t.Context(), &scriptedWorkflowBackend{responses: piHappyMessages()})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		bundles  []Bundle
		fallback []string
	}{
		{[]Bundle{p}, []string{PiWorkflowID}}, {[]Bundle{pi, p}, nil},
	} {
		r, err := Coverage(groups, tc.bundles)
		if err != nil || !slices.Equal(r.Fallback, tc.fallback) || r.Groups[0].Workflow != WorkflowID || r.Configuration == "" {
			t.Fatalf("%+v %v", r, err)
		}
	}
	changed, err := NewPlan(workloadIdentity(t), "another-device", 3, 10, 30, 8192)
	if err != nil {
		t.Fatal(err)
	}
	other, err := changed.Run(t.Context(), &scriptedWorkflowBackend{})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]Bundle{nil, {other, pi}, {p, p}} {
		if _, err := Coverage(groups, bad); err == nil {
			t.Fatal("ambiguous coverage")
		}
	}
	pi.Report.Counts.Accepted++
	if _, err := Coverage(groups, []Bundle{pi}); err == nil {
		t.Fatal("forged report")
	}
}

func TestCoverageRetainsFallback(t *testing.T) {
	for _, tc := range []struct {
		provider string
		n        int
		fault    error
		want     string
	}{
		{PiProviderFake, 3, nil, "unproven"}, {PiProviderLocal, 1, nil, "inconclusive"}, {PiProviderLocal, 3, errors.New("offline"), "blocked"},
	} {
		b, err := piTestPlan(t, tc.provider, tc.n).Run(t.Context(), &scriptedWorkflowBackend{responses: piHappyMessages(), chatErr: tc.fault})
		if err != nil {
			t.Fatal(err)
		}
		r, err := Coverage([]string{PiWorkflowID}, []Bundle{b})
		if err != nil || len(r.Fallback) != 1 || r.Groups[0].State != tc.want {
			t.Fatalf("%+v %v", r, err)
		}
	}
}
