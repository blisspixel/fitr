//go:build !windows && !linux

package main

import (
	"testing"

	"github.com/blisspixel/fitr/internal/autoruntime"
)

func TestOwnedLaunchRefusesThisOperatingSystem(t *testing.T) {
	err := ownedLaunchError(tailorDeps{})
	if !autoruntime.IsUnsupportedPlatformError(err) {
		t.Fatalf("ownedLaunchError = %v, want ErrUnsupportedPlatform", err)
	}
}
