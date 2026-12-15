package main

import (
	"context"
	"testing"
)

func TestDecideAcceptsAllowPagedFlag(t *testing.T) {
	// Missing --spec must still return usage even when --allow-paged is supplied.
	code := cmdDecide(context.Background(), []string{"--allow-paged"})
	if code != exitUsage {
		t.Fatalf("cmdDecide(--allow-paged without --spec) = %d, want %d", code, exitUsage)
	}
}
