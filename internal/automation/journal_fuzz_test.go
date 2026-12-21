package automation

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/blisspixel/fitr/internal/strictjson"
)

func FuzzReplayAutomationJournal(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.auto.journal.v1","plan":{},"events":[]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"schema":"fitr.auto.journal.v1","events":[{"action":"point_curtailed"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > MaximumJournalBytes || strictjson.Validate(data) != nil {
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		var journal Journal
		if err := decoder.Decode(&journal); err != nil {
			return
		}
		st, err := journal.Replay()
		if err == nil && st.Phase == "" {
			t.Fatal("replayed automation journal returned empty phase")
		}
	})
}
