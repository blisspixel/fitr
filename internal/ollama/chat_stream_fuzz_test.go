package ollama

import (
	"bytes"
	"testing"
	"time"
)

func FuzzParseChatNDJSONStream(f *testing.F) {
	f.Add([]byte("{\"message\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"f\",\"arguments\":\"{\\\"k\\\":1}\"}}]},\"done\":false}\n{\"message\":{\"role\":\"assistant\",\"content\":\"\"},\"done\":true,\"done_reason\":\"stop\",\"prompt_eval_count\":4,\"eval_count\":2}\n"))
	f.Add([]byte("{\"message\":{\"role\":\"assistant\",\"tool_calls\":[{\"function\":{\"name\":\"f\",\"arguments\":{\"k\":1}}}]},\"done\":true,\"done_reason\":\"stop\"}\n"))
	f.Add([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"ok\"},\"done\":false}\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			return
		}
		_, _, _ = ParseChatNDJSONStream(bytes.NewReader(data), time.Time{}, "", 64)
	})
}
