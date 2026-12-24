//go:build !windows

package device

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSoCFamilyNamesArmLinuxWithoutInventingAModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "family")
	if got := socCPUName(path, "arm64"); got != "arm64" {
		t.Fatalf("missing family = %q", got)
	}
	for raw, want := range map[string]string{
		"Snapdragon\n": "Snapdragon arm64", "\n": "arm64", "bad\x1b[31m": "arm64",
		strings.Repeat("x", 65): "arm64",
	} {
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := socCPUName(path, "arm64"); got != want {
			t.Fatalf("family %q = %q, want %q", raw, got, want)
		}
	}
}
