package advise

import "testing"

func FuzzParseLlamaLoadLog(f *testing.F) {
	f.Add([]byte("llama_context: n_ctx = 65536\nload_tensors: ROCm0 model buffer size = 100.50 MiB\n"))
	f.Add([]byte("ROCm0: failed to allocate 3686.40 MiB compute buffer\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		rec := ParseLlamaLoadLog(data)
		if rec.Schema != RuntimeBuffersSchema {
			t.Fatalf("unexpected schema %q", rec.Schema)
		}
	})
}
