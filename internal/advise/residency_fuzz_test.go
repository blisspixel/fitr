package advise

import "testing"

func FuzzParseProcPagingCounters(f *testing.F) {
	f.Add([]byte("4242 (llama-server) S 1 4242 4242 0 -1 4194304 100 0 5000 0 10 2 0 0 20 0 1 0 12345"))
	f.Add([]byte("4242 (a ) b) R 1 2 3 4 5 6 7 8 9 10"))
	f.Add([]byte("rchar: 100\nread_bytes: 40000000000\n"))
	f.Add([]byte("read_bytes: not-a-number\n"))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		if n, ok := ParseProcIOBytes(data); !ok && n != 0 {
			t.Fatalf("ParseProcIOBytes returned %d with ok=false", n)
		}
		if n, ok := ParseProcStatMajFlt(data); !ok && n != 0 {
			t.Fatalf("ParseProcStatMajFlt returned %d with ok=false", n)
		}
	})
}
