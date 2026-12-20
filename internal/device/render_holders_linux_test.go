package device

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestRenderHolderScanCoverage(t *testing.T) {
	for _, tc := range []struct {
		name             string
		complete, shared bool
	}{
		{"absent", false, false}, {"missing_fd", false, false}, {"bad_link", false, false},
		{"truncated", false, false}, {"interrupted", false, false}, {"second_holder", true, true},
		{"partial_positive", false, true}, {"empty", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "2", "fd")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			src := DefaultLinuxFootprintSources(root, "", 1)
			src.ReadStatus = func() (ProcStatusRSS, error) { return ProcStatusRSS{RSSAnonBytes: 4096}, nil }
			src.ReadGTTUsed = func() (string, uint64, bool) { return "card1", 4096, true }
			src.ReadMemInfo = func() (uint64, uint64, bool) { return 100000, 0, true }
			src.ReadVMStat = func() (uint64, uint64, bool) { return 1, 0, true }
			src.ReadProcessIdentity = func() (string, bool) { return "same", true }
			src.AssessExternalDrift = func() (bool, bool) { return false, true }
			src.readClientGTT = nil
			s := NewProcessFootprintSampler(0, src)
			s.CaptureBaseline()
			s.SampleOnce()
			setHolderFixture(t, root, dir, tc.name, tc.shared)
			if tc.name == "interrupted" {
				s.SampleOnce()
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			r := s.Stop()
			if r.Contaminated != tc.shared || r.FitCleanly != (tc.complete && !tc.shared) || (!tc.complete && len(r.UnresolvedReasons) == 0) {
				t.Fatalf("clean=%t shared=%t unresolved=%v", r.FitCleanly, r.Contaminated, r.UnresolvedReasons)
			}
		})
	}
}

func setHolderFixture(t *testing.T, root, dir, name string, shared bool) {
	t.Helper()
	switch name {
	case "absent":
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
	case "missing_fd", "interrupted":
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	case "bad_link", "partial_positive":
		if err := os.WriteFile(filepath.Join(dir, "3"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	case "truncated":
		for i := range 257 {
			if err := os.Symlink("/dev/null", filepath.Join(dir, strconv.Itoa(i))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if shared {
		if err := os.Symlink("/dev/dri/renderD128", filepath.Join(dir, "4")); err != nil {
			t.Fatal(err)
		}
	}
}
