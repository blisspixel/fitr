package experiment

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzParseToolCatalog(f *testing.F) {
	f.Add([]byte(`{"tools":[{"name":"list_items","description":"List items","inputSchema":{"type":"object","properties":{"limit":{"type":"integer"}}}}]}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"a","inputSchema":{"type":"object","oneOf":[{"required":["x"]}]}}]}}`))
	f.Add([]byte(`{"tools":[{"name":"a","inputSchema":{"type":"object"}}],"nextCursor":"more"}`))
	f.Add([]byte(`{"tools":[]}`))
	f.Add([]byte(`not json`))

	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := ParseToolCatalog(data)
		if err != nil {
			return
		}
		if parsed.Summary.ToolCount != len(parsed.Tools) || parsed.Summary.ToolCount < 1 {
			t.Fatalf("inconsistent tool count: summary=%d tools=%d", parsed.Summary.ToolCount, len(parsed.Tools))
		}
		if !strings.HasPrefix(parsed.Summary.CatalogSHA256, "sha256:") {
			t.Fatalf("invalid catalog digest %q", parsed.Summary.CatalogSHA256)
		}
		// Summary JSON must never panic or contain raw tool descriptions.
		if _, err := json.Marshal(parsed.Summary); err != nil {
			t.Fatalf("marshal summary: %v", err)
		}
	})
}
