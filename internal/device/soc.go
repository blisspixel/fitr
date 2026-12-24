//go:build !windows

package device

import (
	"strings"

	"github.com/blisspixel/fitr/internal/boundedio"
)

const (
	// sysfs attributes report one page as their size, whatever they hold.
	maxSysfsAttribute = 64 << 10
	maxSoCFamilyBytes = 64
)

// socCPUName names an arm64 Linux part from the kernel's soc_device family.
// /proc/cpuinfo has no "model name" line there. Numeric SoC IDs are not mapped
// to product names, because that table would be fitr's invention.
func socCPUName(path, fallback string) string {
	raw, err := boundedio.ReadFile(path, maxSysfsAttribute)
	if err != nil {
		return fallback
	}
	name := strings.TrimSpace(string(raw))
	if name == "" || len(name) > maxSoCFamilyBytes || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r > '~' }) {
		return fallback
	}
	return name + " " + fallback
}
