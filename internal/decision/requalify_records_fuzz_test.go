package decision

import "testing"

func FuzzLoadRequalificationClaims(f *testing.F) {
	f.Add([]byte(`{"schema":"fitr.requalification-claims.v1","claims":[{"id":"quality","depends_on":["artifact_digest","runtime"]}]}`))
	f.Add([]byte(`{"schema":"fitr.requalification-claims.v1","claims":[{"id":"empty"}]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = LoadRequalificationClaims(data)
	})
}
