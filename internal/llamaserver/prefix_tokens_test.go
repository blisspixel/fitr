package llamaserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrefixTokenCountChecksPlainContentAndRedactsErrors(t *testing.T) {
	for _, response := range []string{`{"tokens":[0,2]}`, `{}`, `{"tokens":[null]}`, `{"tokens":[-1]}`, `{"tokens":[1],"tokens":[2]}`, "private"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if r.Method != http.MethodPost || r.URL.Path != "/tokenize" || json.NewDecoder(r.Body).Decode(&body) != nil || body["content"] != "private" || body["add_special"] != false || body["parse_special"] != false {
				t.Error("unexpected tokenization request")
			}
			if response == "private" {
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = io.WriteString(w, response)
		}))
		c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
		n, err := c.PrefixTokenCount(t.Context(), "private")
		srv.Close()
		if response == `{"tokens":[0,2]}` {
			if n != 2 || err != nil {
				t.Fatal(n, err)
			}
		} else if n != 0 || err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("bad response %s returned %d %v", response, n, err)
		}
	}
}

func FuzzPrefixTokenResponse(f *testing.F) {
	f.Add(`{"tokens":[0,42]}`)
	f.Add(`{"tokens":[null]}`)
	f.Fuzz(func(t *testing.T, data string) {
		ids, err := tokenIDs(&http.Response{Body: io.NopCloser(strings.NewReader(data))})
		n := len(ids)
		if (err == nil) != (n > 0) {
			t.Fatal(n, err)
		}
	})
}
