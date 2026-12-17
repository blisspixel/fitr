package main

import (
	"strings"
	"testing"
)

func TestBoardOpensUnrankedHistoryWhenRuntimeIsUnobserved(t *testing.T) {
	for _, gate := range []string{"config", "compute"} {
		t.Run(gate, func(t *testing.T) {
			t.Setenv("FITR_RESULTS", t.TempDir())
			saveCurrentResults(t, reportGateFixture(t, gate), reportGateFixture(t, "contaminated"), reportGateFixture(t, "observed"))
			for _, mode := range []string{"plain", "rich", "json", "none"} {
				var stdout string
				stderr, code := captureTopStderr(t, func() int {
					var inner int
					stdout, inner = captureTopStdout(t, func() int { return cmdBoard(t.Context(), []string{"--display", mode}) })
					return inner
				})
				if mode == "json" || mode == "none" {
					if code != exitError || stdout != "" || strings.Contains(stderr, "fitr run ") {
						t.Errorf("expected refusal without a blind retry in %s, got %d %q %q", mode, code, stdout, stderr)
					}
					continue
				}
				if code != exitOK || !strings.Contains(stdout, "UNRANKED") || !strings.Contains(stdout, "fitr top history") || !strings.Contains(stdout, "  "+gate+" ") || !strings.Contains(stderr, "INCONCLUSIVE") {
					t.Errorf("%s lost history or refusal, got %d %q %q", mode, code, stdout, stderr)
				}
				for _, forbidden := range []string{"contaminated", "  observed ", "tok/s", "PASS", "FAIL", "fitr run ", "winner"} {
					if strings.Contains(stdout, forbidden) {
						t.Errorf("unexpected %q in %q", forbidden, stdout)
					}
				}
			}
		})
	}
}

func TestBoardHistoryNeverRescuesOtherExclusions(t *testing.T) {
	for _, gate := range []string{"contaminated", "context", "observed"} {
		t.Run(gate, func(t *testing.T) {
			t.Setenv("FITR_RESULTS", t.TempDir())
			saveCurrentResults(t, reportGateFixture(t, gate))
			out, code := captureTopStdout(t, func() int { return cmdBoard(t.Context(), []string{"--display", "plain"}) })
			if code != exitError || out != "" {
				t.Fatalf("exit %d, unexpected history %s", code, out)
			}
		})
	}
}

func TestBoardHistoryRespectsMachineAndEvidenceScope(t *testing.T) {
	r := reportGateFixture(t, "config")
	other := r.Device
	other.GPU += " other"
	cmd := boardCommand{mode: "plain", current: true}
	if writeUnrankedHistory(cmd, []*Result{r}, other) {
		t.Fatal("included another machine")
	}
	if writeUnrankedHistory(cmd, []*Result{nil, reportGateFixture(t, "clean")}, r.Device) {
		t.Fatal("included rankable or absent evidence")
	}
	r.Contamination = []string{"other model"}
	if writeUnrankedHistory(cmd, []*Result{r}, r.Device) {
		t.Fatal("included contaminated evidence")
	}
}
