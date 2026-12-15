package contextquality

import "testing"

func FuzzDecodeTokenConditionBundle(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.context-token-account.bundle.v2","plan":{},"observations":{"cases":[]}}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = DecodeAndEvaluateConditionBundle(data)
	})
}
