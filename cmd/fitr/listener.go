package main

import (
	"context"
	"net"
	"runtime"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/listen"
	"github.com/blisspixel/fitr/internal/llm"
)

func listenerPlan(backend llm.Backend, goos string) string {
	if goos != "linux" || backend.Name() != "llama-server" {
		return ""
	}
	ep, err := listen.ParseEndpoint(backend.URL())
	if err != nil || !ep.Local || !net.ParseIP(ep.Host).IsLoopback() {
		return ""
	}
	return device.ListenerPolicyV1
}

type listenerObservation struct {
	bound   func() bool
	read    func() (device.ProcPagingCounters, bool)
	sampler *device.ProcessFootprintSampler
	invalid bool
	phases  []device.PagingDelta
}

func (run *runExecution) planListener() {
	run.result.TaskPlan.ListenerPolicy = listenerPlan(run.backend, runtime.GOOS)
}

func (run *runExecution) observeListener(ctx context.Context) func() {
	if run.result.TaskPlan.ListenerPolicy == device.ListenerPolicyV1 {
		ep, err := listen.ParseEndpoint(run.backend.URL())
		if err == nil {
			run.listener = startListenerObservation(ctx, ep)
		}
	}
	return func() {
		run.listener.finish(run.result)
		run.listener = nil
	}
}

func (o *listenerObservation) stable() bool {
	if o == nil || o.invalid {
		return false
	}
	o.invalid = !o.bound()
	return !o.invalid
}

func (o *listenerObservation) measure(name string, fn func() error) error {
	if name == "memory" || name == "interpreter" || !o.stable() {
		return fn()
	}
	before, ok := o.read()
	if err := fn(); err != nil {
		return err
	}
	after, available := o.read()
	if o.stable() && ok && available {
		if d := after.Subtract(before, name); d.Complete() {
			o.phases = append(o.phases, d)
		}
	}
	return nil
}

func (o *listenerObservation) finish(r *Result) {
	if o == nil {
		return
	}
	var fp *device.ProcessFootprintReceipt
	if o.sampler != nil {
		receipt := o.sampler.Stop()
		if receipt.ProcessIdentityChanged {
			return
		}
		if receipt.Samples > 0 {
			fp = &receipt
		}
	}
	if !o.stable() {
		return
	}
	r.Paging = o.phases
	r.ProcessFootprint = fp
}
