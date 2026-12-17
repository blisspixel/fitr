package device

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPUFixtureKeepsKernelConfigurationReadOnly(t *testing.T) {
	root := t.TempDir()
	amdDRMFixture(t, root, "card0", "0000:c1:00.0")
	paths := map[string]string{
		"proc/meminfo":                          "MemTotal: 67108864 kB\nSwapTotal: 8388608 kB\n",
		"sys/module/ttm/parameters/pages_limit": "7946487\n",
		"sys/kernel/kexec_crash_size":           "4563402752\n",
		"proc/cmdline":                          "quiet\n",
		"boot/config":                           "unchanged\n",
	}
	for path, body := range paths {
		f := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0400); err != nil {
			t.Fatal(err)
		}
	}
	a := ReadUnifiedPoolAccountAt(filepath.Join(root, "proc"), filepath.Join(root, "sys"), filepath.Join(root, "drm"))
	if a.GTTLimitSource != "ttm.pages_limit" || a.GTTTotalBytes == nil || *a.GTTTotalBytes != 32548810752 ||
		a.UMACarveoutBytes == nil || *a.UMACarveoutBytes != 2<<30 || a.SwapTotalBytes == nil || *a.SwapTotalBytes != 8<<30 {
		t.Fatalf("account %+v", a)
	}
	obs, err := ComputeAPUTransientAvailability(a, new(uint64(10<<30)), time.Unix(1, 0), time.Unix(2, 0))
	if err != nil || obs.GTTHeadroomBytes != 32548810752-536870912 || obs.AvailableBytes != 10<<30 {
		t.Fatalf("obs=%+v err=%v", obs, err)
	}
	advice := FormatAPUPoolLeverAdvice(a, 8<<30)
	if len(advice) != 2 || !strings.Contains(advice[0], "ttm.pages_limit=") {
		t.Fatalf("advice %q", advice)
	}
	for path, body := range paths {
		if v, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(v) != body {
			t.Fatalf("modified %s", path)
		}
	}
}
