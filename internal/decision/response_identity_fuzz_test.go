package decision

import "testing"

func FuzzDecodeResponseEnvelope(f *testing.F) {
	f.Add([]byte(`{"requested_alias":"gemini-2.5-pro","lane":"api/v1beta/generateContent","http_status":200,"responseId":"resp-01","modelVersion":"gemini-2.5-pro-001"}`))
	f.Add([]byte(`{"requested_alias":"gemini-2.5-pro","lane":"api/v1beta/generateContent","http_status":200,"responseId":"resp-02"}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodeResponseEnvelope(data)
	})
}
