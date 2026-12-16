//go:build !linux

package main

import (
	"context"

	"github.com/blisspixel/fitr/internal/listen"
)

func startListenerObservation(context.Context, listen.Endpoint) *listenerObservation { return nil }
