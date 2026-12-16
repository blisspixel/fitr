package device

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFootprintSourcesRejectAmbiguousCounters(t *testing.T) {
	p := t.TempDir()
	if err := os.Mkdir(filepath.Join(p, "5"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"RssAnon: 10 kB\n", "RssShmem: 0 kB\nRssFile: 8 kB\nRssAnon: 4 B\n", "RssFile: 6 kB\nRssShmem: 0 kB\nRssAnon: 2 kB\nRssAnon: 8 kB\n"} {
		if err := os.WriteFile(filepath.Join(p, "5", "status"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadProcStatusRSS(p, 5); err == nil {
			t.Error("ambiguous RSS accepted")
		}
	}
	if _, found := ParseProcVMStat([]byte("pswpout 5\npswpout 0\n"))["pswpout"]; found {
		t.Error("duplicate swap counter accepted")
	}
	if _, _, ok := ParseProcMemInfoCounters([]byte("MemAvailable: 42 kB\nSwapTotal: 4 kB\nSwapFree: 0 kB\nSwapFree: 4 kB\n")); ok {
		t.Error("duplicate meminfo accepted")
	}
}
func TestFootprintPressureCountersCannotGoBackwards(t *testing.T) {
	n := uint64(3)
	s := NewProcessFootprintSampler(time.Second, FootprintSampleSources{
		ReadVMStat:  func() (uint64, uint64, bool) { return n, n, true },
		ReadMemInfo: func() (uint64, uint64, bool) { return 10, 0, true },
	})
	s.CaptureBaseline()
	n = 2
	r := s.Stop()
	if r.System.OOMKillDeltaObserved || r.System.PswpoutDeltaObserved || r.FitCleanly {
		t.Fatalf("reset counters credited as clean: %+v", r.System)
	}
}
