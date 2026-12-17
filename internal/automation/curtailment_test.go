package automation

import (
	"math"
	"testing"

	"github.com/blisspixel/fitr/internal/stats"
)

func TestAssessExplorationCurtailment48At075Floor(t *testing.T) {
	// With 48 planned observations and a 0.75 floor (#184):
	// 6 failures (42/48 best case) still has Wilson Lo >= 0.75.
	sixFail, err := AssessExplorationCurtailment("exploration", 0, 6, 48, 0.75)
	if err != nil {
		t.Fatal(err)
	}
	if !sixFail.CanQualify || sixFail.TerminalReason != "" {
		t.Fatalf("expected 6 failures of 48 to remain feasible, got %+v", sixFail)
	}

	// 7 failures (41/48 best case) drops plain-Wilson Lo below 0.75 -> curtailed.
	sevenFail, err := AssessExplorationCurtailment("exploration", 0, 7, 48, 0.75)
	if err != nil {
		t.Fatal(err)
	}
	if sevenFail.CanQualify || sevenFail.TerminalReason != CurtailmentTerminalReason || sevenFail.UnrunStatus != UnrunCurtailedStatus {
		t.Fatalf("expected 7 failures of 48 to curtail cleanly, got %+v", sevenFail)
	}
	// Verify every clustered completion also stays below 0.75.
	clustered := stats.ClusteredWilson([]stats.Cluster{{Passes: 0, N: 7}, {Passes: 41, N: 41}})
	if clustered.Lo > sevenFail.OptimisticWilsonLo+1e-12 || clustered.Lo >= 0.75 {
		t.Fatalf("clustered lower bound %.6f must stay <= plain-Wilson ceiling %.6f < 0.75", clustered.Lo, sevenFail.OptimisticWilsonLo)
	}
}

func TestAssessExplorationCurtailmentRejectsConfirmationAndInvalid(t *testing.T) {
	if _, err := AssessExplorationCurtailment("confirmation", 0, 7, 48, 0.75); err == nil {
		t.Fatal("confirmation phase must never be curtailed")
	}
	if _, err := AssessExplorationCurtailment("exploration", 5, 4, 48, 0.75); err == nil {
		t.Fatal("observedPasses > observedTotal must fail")
	}
	if _, err := AssessExplorationCurtailment("exploration", 0, 1, 48, math.NaN()); err == nil {
		t.Fatal("NaN requiredMinRate must fail")
	}
	if _, err := AssessExplorationCurtailment("exploration", 0, 1, 48, 0); err == nil {
		t.Fatal("zero requiredMinRate must fail")
	}
}

func TestCurtailmentNeedsAnUnfinishedExploration(t *testing.T) {
	for _, n := range []int{0, 48} {
		if a, err := AssessExplorationCurtailment("exploration", 0, n, 48, 0.99); err == nil && a.TerminalReason != "" {
			t.Errorf("curtailed at %d observations without an active partial battery", n)
		}
	}
}
