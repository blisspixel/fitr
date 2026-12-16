package main

import (
	"context"
	"strings"
	"testing"
)

func TestServerLogKeepsPassiveModeAndCacheTypes(t *testing.T) {
	for _, flag := range []string{"--load", "--pull", "--fit", "--runtime-memory"} {
		_, _, code := captureCommandOutput(t, func() int {
			_, status, _ := parseAdviseCommand([]string{"model", "--ctx", "8192", "--server-log", "input.log", flag})
			return status
		})
		if code != exitUsage {
			t.Errorf("accepted %s with a passive log", flag)
		}
	}
	text, _, code := captureCommandOutput(t, func() int {
		return cmdAdvise(context.Background(), []string{"--server-log", "../../internal/advise/testdata/runtime-buffers/b12774.txt", "--display", "plain"})
	})
	if code != 0 || !strings.Contains(text, "k=f16 v=f16") {
		t.Errorf("missing recorded cache types: %s", text)
	}
}
