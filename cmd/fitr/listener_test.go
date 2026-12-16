package main

import (
	"errors"
	"testing"

	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/llm"
)

type listenerTestBackend struct {
	llm.Backend
	name, url string
}

func (b listenerTestBackend) Name() string { return b.name }
func (b listenerTestBackend) URL() string  { return b.url }

func TestListenerPlanningRequiresLocalLinuxLlama(t *testing.T) {
	backend := listenerTestBackend{name: "llama-server", url: "http://127.0.0.1:8000"}
	if listenerPlan(backend, "linux") != device.ListenerPolicyV1 || listenerPlan(backend, "windows") != "" {
		t.Fatal("platform guard")
	}
	for _, url := range []string{"bad", "http://0.0.0.0:80", "http://example.org:80", "http://localhost:8000"} {
		backend.url = url
		if listenerPlan(backend, "linux") != "" {
			t.Errorf("observing %s", url)
		}
	}
	backend.name, backend.url = "ollama", "http://127.0.0.1:8000"
	if listenerPlan(backend, "linux") != "" {
		t.Fatal("non-llama listener")
	}
}

func TestListenerPhaseRequiresContinuousOwnership(t *testing.T) {
	for _, drift := range []bool{false, true} {
		stable := true
		counters := device.ProcPagingCounters{}
		o := &listenerObservation{bound: func() bool { return stable }, read: func() (device.ProcPagingCounters, bool) { return counters, true }}
		if err := o.measure("speed", func() error { counters.MajFlt = 1; counters.ReadBytes = 1024; return nil }); err != nil {
			t.Fatal(err)
		}
		fault := errors.New("phase failed")
		if err := o.measure("tools", func() error { return fault }); !errors.Is(err, fault) {
			t.Fatal(err)
		}
		if err := o.measure("checks", func() error { stable = !drift; return nil }); err != nil {
			t.Fatal(err)
		}
		stable = true
		r := &Result{}
		o.finish(r)
		if drift {
			if len(r.Paging) != 0 {
				t.Fatal("saved stale process")
			}
		} else if len(r.Paging) != 2 || *r.Paging[0].ReadBytesDelta != 1024 || *r.Paging[1].MajFltDelta != 0 {
			t.Fatal(r.Paging)
		}
	}
}
