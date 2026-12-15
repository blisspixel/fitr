package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

func scorePtr(v float64) *float64 { return &v }

func testCrossingTarget() PublishedScoreTarget {
	return PublishedScoreTarget{
		Models:    [2]string{"model-alpha-32b", "model-beta-32b"},
		Harnesses: [2]string{"pi", "opencode"},
		Benchmark: "swe-bench-verified",
		Split:     "full-500",
		Protocol:  "bash-only-64k",
		Budget:    "100 steps / 3600s",
		Unit:      "resolved_rate",
	}
}

func testPublishedEntry(model, quant, harness, harnessVer, protocol string, score float64) PublishedScoreEntry {
	return PublishedScoreEntry{
		Model:          model,
		Quant:          quant,
		Harness:        harness,
		HarnessVersion: harnessVer,
		Benchmark:      "swe-bench-verified",
		Split:          "full-500",
		Date:           "2026-12-01",
		Protocol:       protocol,
		Budget:         "100 steps / 3600s",
		Source:         "https://example.org/evals/2026-12-01",
		Score:          scorePtr(score),
		Unit:           "resolved_rate",
	}
}

func TestPublishedScoresComplete2x2Crossing(t *testing.T) {
	target := testCrossingTarget()
	entries := []PublishedScoreEntry{
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.62),
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "opencode", "1.4.0", "bash-only-64k", 0.58),
		testPublishedEntry("model-beta-32b", QuantUndisclosed, "pi", "0.85.1", "bash-only-64k", 0.55),
		testPublishedEntry("model-beta-32b", QuantUndisclosed, "opencode", "1.4.0", "bash-only-64k", 0.61),
	}
	matrix, err := BuildPublishedScoreCrossing(target, entries)
	if err != nil {
		t.Fatalf("BuildPublishedScoreCrossing: %v", err)
	}
	if matrix.CrossingState != CrossingComplete || matrix.LocalQualification || matrix.GlobalScore || matrix.RefusalReason != "" {
		t.Fatalf("unexpected complete crossing: %+v", matrix)
	}
	for r := range 2 {
		for c := range 2 {
			if matrix.Cells[r][c].State != CellObserved {
				t.Fatalf("cell [%d][%d] = %+v, want observed", r, c, matrix.Cells[r][c])
			}
		}
	}
	joined := strings.Join(matrix.Lines(), "\n")
	if !strings.Contains(joined, "quant=undisclosed") || !strings.Contains(joined, "not a local qualification") {
		t.Fatalf("lines missing undisclosed quant or non-qualification note:\n%s", joined)
	}
}

func TestPublishedScoresRefusesMixedProtocolSuperficiallyCompleteCrossing(t *testing.T) {
	target := testCrossingTarget()
	// Superficially complete 4 cells, but model-beta + opencode came from a
	// different protocol ("tool-search-128k" instead of "bash-only-64k").
	entries := []PublishedScoreEntry{
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.62),
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "opencode", "1.4.0", "bash-only-64k", 0.58),
		testPublishedEntry("model-beta-32b", "BF16", "pi", "0.85.1", "bash-only-64k", 0.55),
		testPublishedEntry("model-beta-32b", "BF16", "opencode", "1.4.0", "tool-search-128k", 0.74),
	}
	matrix, err := BuildPublishedScoreCrossing(target, entries)
	if err != nil {
		t.Fatalf("BuildPublishedScoreCrossing: %v", err)
	}
	if matrix.CrossingState != CrossingSingleModelPair || matrix.ComparableModel != "model-alpha-32b" {
		t.Fatalf("expected single_model_pair_only for model-alpha-32b, got %+v", matrix)
	}
	if matrix.Cells[1][1].State != CellIncompatible || !strings.Contains(matrix.Cells[1][1].Reason, "protocol") {
		t.Fatalf("mixed-protocol cell must be incompatible with protocol reason: %+v", matrix.Cells[1][1])
	}
	if matrix.LocalQualification || matrix.GlobalScore {
		t.Fatal("published crossing must never claim local qualification or global score")
	}

	// If both models mix protocols or harness versions, the entire crossing is incomparable.
	mixedBoth := []PublishedScoreEntry{
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.62),
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "opencode", "1.4.0", "bash-only-64k", 0.58),
		testPublishedEntry("model-beta-32b", "BF16", "pi", "0.86.0", "bash-only-64k", 0.55),
		testPublishedEntry("model-beta-32b", "BF16", "opencode", "1.4.0", "tool-search-128k", 0.74),
	}
	incomp, err := BuildPublishedScoreCrossing(target, mixedBoth)
	if err != nil {
		t.Fatalf("BuildPublishedScoreCrossing mixedBoth: %v", err)
	}
	if incomp.CrossingState != CrossingIncomparable || incomp.ComparableModel != "" {
		t.Fatalf("expected incomparable when both rows have mismatched cells, got %+v", incomp)
	}
	if incomp.Cells[0][0].State != CellIncompatible || incomp.Cells[1][0].State != CellIncompatible {
		t.Fatalf("mismatched harness versions across models must mark column incompatible: %+v %+v", incomp.Cells[0][0], incomp.Cells[1][0])
	}
}

func TestPublishedScoresMarksMissingAndDuplicateCellsExplicitly(t *testing.T) {
	target := testCrossingTarget()
	entries := []PublishedScoreEntry{
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.62),
		testPublishedEntry("model-alpha-32b", "Q4_K_M", "opencode", "1.4.0", "bash-only-64k", 0.58),
		testPublishedEntry("model-beta-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.50),
		testPublishedEntry("model-beta-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.51),
	}
	matrix, err := BuildPublishedScoreCrossing(target, entries)
	if err != nil {
		t.Fatalf("BuildPublishedScoreCrossing: %v", err)
	}
	if matrix.Cells[1][0].State != CellIncompatible || !strings.Contains(matrix.Cells[1][0].Reason, "multiple published entries") {
		t.Fatalf("duplicate cell must be incompatible: %+v", matrix.Cells[1][0])
	}
	if matrix.Cells[1][1].State != CellMissing || matrix.Cells[1][1].Reason == "" {
		t.Fatalf("absent cell must be missing with reason: %+v", matrix.Cells[1][1])
	}
	if matrix.CrossingState != CrossingSingleModelPair || matrix.ComparableModel != "model-alpha-32b" {
		t.Fatalf("expected single_model_pair_only: %+v", matrix)
	}
}

func TestDecodePublishedScoreCrossingInputRoundTripAndRejectsBadJSON(t *testing.T) {
	doc := PublishedScoreCrossingInput{
		Schema: PublishedScoreCrossingInputSchema,
		Target: testCrossingTarget(),
		Entries: []PublishedScoreEntry{
			testPublishedEntry("model-alpha-32b", "Q4_K_M", "pi", "0.85.1", "bash-only-64k", 0.62),
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePublishedScoreCrossingInput(raw)
	if err != nil {
		t.Fatalf("DecodePublishedScoreCrossingInput: %v", err)
	}
	if got.CrossingState != CrossingIncomparable || got.Cells[0][0].State != CellObserved || got.Cells[0][1].State != CellMissing {
		t.Fatalf("unexpected decoded matrix: %+v", got)
	}

	// Reject empty quant (must say "undisclosed" explicitly), duplicate JSON keys, and embedded credentials.
	badEntry := doc
	badEntry.Entries = []PublishedScoreEntry{testPublishedEntry("model-alpha-32b", "", "pi", "0.85.1", "bash-only-64k", 0.62)}
	badRaw, _ := json.Marshal(badEntry)
	if _, err := DecodePublishedScoreCrossingInput(badRaw); err == nil {
		t.Fatal("empty quant must be rejected; undisclosed quant must be explicit")
	}
	if _, err := DecodePublishedScoreCrossingInput([]byte(`{"schema":"fitr.published-score-crossing-input.v1","schema":"dup"}`)); err == nil {
		t.Fatal("duplicate key JSON must be rejected")
	}
}
