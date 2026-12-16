package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/listen"
)

// Resolve the listener at phase boundaries, and check its start ticks
// during sampling. Never persist a PID, an executable path or a boot tick.
func startListenerObservation(ctx context.Context, ep listen.Endpoint) *listenerObservation {
	pid, err := listen.ListeningPID(ep)
	if err != nil {
		return nil
	}
	exe, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil || filepath.Base(exe) != "llama-server" {
		return nil
	}
	ticks, err := listen.ProcessStartTicks(pid)
	if err != nil {
		return nil
	}
	stable := func() bool {
		current, err := listen.ProcessStartTicks(pid)
		return err == nil && current == ticks
	}
	o := &listenerObservation{
		bound: func() bool {
			owner, err := listen.ListeningPID(ep)
			return err == nil && owner == pid && stable()
		},
		read: func() (device.ProcPagingCounters, bool) { return device.ReadProcPaging("/proc", pid) },
	}
	if !o.stable() {
		return nil
	}
	sources := device.DefaultLinuxFootprintSources("/proc", "/sys/class/drm", pid)
	if _, _, ok := sources.ReadGTTUsed(); ok {
		sources.ReadProcessIdentity = func() (string, bool) { return strconv.FormatUint(ticks, 10), stable() }
		o.sampler = device.NewProcessFootprintSampler(500*time.Millisecond, sources)
		// The listener already exists. An in-run baseline is diagnostic only.
		o.sampler.Start(ctx)
	}
	return o
}
