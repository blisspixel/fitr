package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/decision"
	"github.com/blisspixel/fitr/internal/role"
)

func TestPagingVisibleBesideMeasuredPerformance(t *testing.T) {
	const reason = "speed paged. read_bytes_delta=100"
	var board, review, plain bytes.Buffer
	writeBoardRowTail(&board, BoardRow{PagingReason: reason}, palette{}, glyphs{})
	writeRoleReviewCandidate(&review, palette{}, 90, role.ReviewReport{}, 0, role.Candidate{Evaluation: &decision.Evaluation{PagingReason: reason}})
	c := analysis.Capacity{PagingReason: reason, Paged: true}
	d := textDisplay{}
	d.resultCapacity(&plain, Meta{Analysis: &analysis.Report{Capacity: c}}, 90)
	facts := htmlCapacityFacts(c)
	if len(facts) == 0 || facts[0].V != reason {
		t.Fatal(facts)
	}
	for name, output := range map[string]string{"board": board.String(), "review": review.String(), "plain": plain.String()} {
		if !strings.Contains(output, reason) {
			t.Errorf("%s hides paging: %q", name, output)
		}
	}
}
