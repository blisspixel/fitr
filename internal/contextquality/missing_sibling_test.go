package contextquality

import "testing"

func TestMissingOrInsufficientSiblingCellsFailClosed(t *testing.T) {
	plan := testPlan(t, 2048, 4096, 8192)
	complete := answeredObservations(t, plan)

	// Dropping even one sibling cell from the 4096 tier must not silently shrink
	// the denominator or award a verified prefix at 4096 or 8192.
	dropped := append([]Observation(nil), complete[:10]...)
	dropped = append(dropped, complete[11:]...)
	rep, err := Analyze(plan, dropped)
	if err != nil {
		t.Fatalf("Analyze with missing sibling returned unexpected error: %v", err)
	}
	if rep.Complete {
		t.Fatal("report with missing sibling cell must not be marked complete")
	}
	if rep.Counts.Planned != 27 || rep.Counts.Unavailable != 1 {
		t.Fatalf("missing sibling must preserve planned=27 and record unavailable=1, got %+v", rep.Counts)
	}
	if rep.VerifiedPrefixUTF8Bytes != nil {
		t.Fatalf("missing sibling must suppress verified prefix, got %d", *rep.VerifiedPrefixUTF8Bytes)
	}
}
