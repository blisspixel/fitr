//go:build linux

package device

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestReadUnifiedPoolAccountLinuxSysfsFixture(t *testing.T) {
	base := t.TempDir()
	procRoot := filepath.Join(base, "proc")
	sysRoot := filepath.Join(base, "sys")
	drmRoot := filepath.Join(sysRoot, "class", "drm")
	devDir := filepath.Join(drmRoot, "card0", "device")
	gcDir := filepath.Join(devDir, "ip_discovery", "die", "0", "GC", "0")
	drvDir := filepath.Join(sysRoot, "bus", "pci", "drivers", "amdgpu")
	for _, d := range []string{
		procRoot,
		filepath.Join(sysRoot, "kernel"),
		filepath.Join(sysRoot, "module", "ttm", "parameters"),
		gcDir, drvDir,
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, content string) {
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(procRoot, "meminfo"), "MemTotal: 197132288 kB\nSwapTotal: 8388608 kB\n")
	write(filepath.Join(sysRoot, "kernel", "kexec_crash_size"), "4563402752\n")
	write(filepath.Join(sysRoot, "module", "ttm", "parameters", "pages_limit"), "46137344\n")
	write(filepath.Join(devDir, "vendor"), "0x1002\n")
	if err := os.Symlink(drvDir, filepath.Join(devDir, "driver")); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(gcDir, "major"), "11\n")
	write(filepath.Join(gcDir, "minor"), "5\n")
	write(filepath.Join(gcDir, "revision"), "1\n")
	write(filepath.Join(devDir, "mem_info_vram_total"), "536870912\n")
	write(filepath.Join(devDir, "mem_info_gtt_total"), strconv.FormatUint(188_978_561_024, 10)+"\n")
	write(filepath.Join(devDir, "mem_info_gtt_used"), strconv.FormatUint(512_000_000, 10)+"\n")

	acc := ReadUnifiedPoolAccountAt(procRoot, sysRoot, drmRoot)
	if acc.GTTLimitSource != "ttm.pages_limit" || acc.GTTTotalBytes == nil || *acc.GTTTotalBytes != 188_978_561_024 {
		t.Fatalf("linux sysfs account = %+v", acc)
	}
	if acc.InstalledBytes != nil || acc.AMDGPUGTTSizeMiB != nil {
		t.Fatalf("absent fields must stay nil: %+v", acc)
	}
}
