package main

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/blisspixel/fitr/internal/advise"
	"github.com/blisspixel/fitr/internal/capacity"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/modelref"
	"github.com/blisspixel/fitr/internal/ollama"
)

// applyHostMemory lets advise answer before a model is loaded on a machine
// with no measured accelerator budget. The assumption is confined to advise:
// device.SelectMemoryCapacity still refuses to turn a missing accelerator into
// CPU placement, so sealed capacity plans are unchanged.
func applyHostMemory(ctx context.Context, in *advise.Input, fp device.Fingerprint, goos string) {
	in.Host, in.HostAvailableBytes = nil, nil
	selected := device.SelectMemoryCapacity(fp)
	assumed := assumeHostMemory(fp, selected, goos)
	if selected.Domain != capacity.DomainHost && !assumed {
		return
	}
	if fp.RAMGb <= 0 || math.IsNaN(fp.RAMGb) || fp.RAMGb >= float64(math.MaxInt64)/advise.GiB {
		return
	}
	in.HaveGB, in.HaveSrc, in.SharedMemory = fp.RAMGb, advise.HostMemorySource, true
	in.Host = &advise.HostMemory{TotalBytes: int64(fp.RAMGb * advise.GiB), PlacementAssumed: assumed}
	if available, source, ok := readSystemMemoryAvailable(ctx); ok && available > 0 {
		in.HostAvailableBytes, in.Host.AvailableSource = &available, source
	}
}

func assumeHostMemory(fp device.Fingerprint, selected device.MemoryCapacity, goos string) bool {
	if goos != "linux" || selected.GB > 0 || strings.HasPrefix(fp.InferenceDevice, "GPU") {
		return false
	}
	// A unified pool without a usable reading was refused on purpose.
	return selected.Domain == "" || selected.Domain == capacity.DomainAccelerator
}

// noteLoadedModels keeps current availability from being charged twice for a
// model that already occupies it.
func noteLoadedModels(in *advise.Input, running []ollama.RunningModel, model string) {
	if in.Host == nil {
		return
	}
	for _, loaded := range running {
		if modelref.SameServed(model, loaded.Name) {
			in.Host.AvailableReason = "this model is already loaded, so free memory excludes it; unload it and repeat"
			return
		}
	}
	in.Host.OtherModels = len(running) > 0
}

// hostSuggestion classifies against what is available now on a machine that
// has no accelerator budget, and names the total beside it. The shortlist then
// answers for everyday use, and a name that needs the whole machine says so.
func hostSuggestion(ctx context.Context, plan suggestionPlan, fp device.Fingerprint, goos string) suggestionPlan {
	if plan.Kind != "unmeasured" {
		return plan
	}
	var in advise.Input
	applyHostMemory(ctx, &in, fp, goos)
	if in.Host == nil || in.HostAvailableBytes == nil {
		return plan
	}
	return suggestionPlan{
		Kind: "host", Source: in.Host.AvailableSource,
		Budget: float64(*in.HostAvailableBytes) / advise.GiB, Total: fp.RAMGb,
	}
}

// wholeMachineNote separates "too big" from "too big beside what is open".
func (plan suggestionPlan) wholeMachineNote(weightBytes int64) string {
	gib := float64(weightBytes) / advise.GiB
	if plan.Kind != "host" || weightBytes <= 0 || gib <= plan.Budget {
		return ""
	}
	if gib < plan.Total {
		return fmt.Sprintf("; its weights are under the %.1f GiB this machine has in total, so closing applications may help", plan.Total)
	}
	return fmt.Sprintf("; its weights also exceed the %.1f GiB this machine has in total", plan.Total)
}
