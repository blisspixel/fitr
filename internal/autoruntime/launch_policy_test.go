package autoruntime

import (
	"runtime"
	"strings"
	"testing"
)

func TestLaunchPolicyNamesPlatformGuard(t *testing.T) {
	prefix := map[string]string{"linux": "linux-process-group-v1;", "windows": "windows-job-v1;"}[runtime.GOOS]
	if prefix != "" && !strings.HasPrefix(launchPolicy, prefix) {
		t.Fatalf("guard policy = %q, want %q", launchPolicy, prefix)
	}
}
