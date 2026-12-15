package discovery

import "testing"

func FuzzDecodePublishedScoreCrossingInput(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.published-score-crossing-input.v1","target":{"models":["m1","m2"],"harnesses":["h1","h2"],"benchmark":"swe-rebench","split":"2026-q4","protocol":"bash-only","budget":"100-steps","unit":"resolved_rate"},"entries":[]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodePublishedScoreCrossingInput(data)
	})
}
