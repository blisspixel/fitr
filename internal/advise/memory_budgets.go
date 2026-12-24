package advise

import (
	"fmt"
	"io"

	"github.com/blisspixel/fitr/internal/render"
)

// MemoryBudget answers one placement question for a host-memory machine from
// the same weights-plus-KV projection (#252). It is arithmetic against a named
// reading. It never becomes a measured fit or a recommendation.
type MemoryBudget struct {
	Name     string  `json:"name"`
	Question string  `json:"question"`
	State    string  `json:"state"`
	Source   string  `json:"source,omitempty"`
	BudgetGB float64 `json:"budget_gb,omitempty"`
	NeedGB   float64 `json:"need_gb,omitempty"`
	// MarginGB is negative by the amount that would have to be freed.
	MarginGB   *float64 `json:"margin_gb,omitempty"`
	LargestCtx int      `json:"largest_ctx,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

const (
	BudgetDedicated  = "dedicated"
	BudgetEveryday   = "everyday"
	BudgetWithin     = "projected_within"
	BudgetOver       = "projected_over"
	BudgetUnmeasured = "unmeasured"

	// HostMemorySource names the physical pool. It is the source label that
	// device.SelectMemoryCapacity uses for observed CPU placement.
	HostMemorySource = "system physical memory"

	hostAssumedGap = "no accelerator memory was measured; this projection assumes CPU placement from system memory"
)

// HostMemory carries both host readings. Available changes by the minute, so
// it is display evidence and never part of a fingerprint.
type HostMemory struct {
	TotalBytes      int64
	AvailableSource string
	// AvailableReason says why current availability cannot answer for this
	// model. It takes precedence over a reading.
	AvailableReason string
	// PlacementAssumed is true when no runtime reported CPU placement.
	PlacementAssumed bool
}

func memoryBudgets(in Input) []MemoryBudget {
	if in.Host == nil || in.Host.TotalBytes <= 0 {
		return nil
	}
	dedicated := MemoryBudget{Name: BudgetDedicated, Question: "if this machine does nothing else", Source: HostMemorySource}
	everyday := MemoryBudget{Name: BudgetEveryday, Question: "beside what is open now", Source: in.Host.AvailableSource}
	sizeBudget(in, &dedicated, in.Host.TotalBytes)
	switch {
	case in.Host.AvailableReason != "":
		everyday.State, everyday.Reason = BudgetUnmeasured, in.Host.AvailableReason
	case in.HostAvailableBytes == nil || *in.HostAvailableBytes <= 0:
		everyday.State, everyday.Reason = BudgetUnmeasured, "current available memory was not measured"
	default:
		sizeBudget(in, &everyday, *in.HostAvailableBytes)
	}
	return []MemoryBudget{dedicated, everyday}
}

func sizeBudget(in Input, b *MemoryBudget, budget int64) {
	b.BudgetGB = round1(float64(budget) / GiB)
	elem, _, _ := kvElemBytes(in)
	ctx := in.Ctx
	if ctx <= 0 {
		ctx = in.Arch.MaxCtx
	}
	kv, ok := ProjectKVBytes(in.Arch, ctx, elem)
	if in.WeightsB <= 0 || !ok || (in.Arch.MaxCtx > 0 && ctx > in.Arch.MaxCtx) {
		b.State, b.Reason = BudgetUnmeasured, "weights plus KV could not be sized at this context"
		return
	}
	need := float64(in.WeightsB) + float64(kv)
	margin := round1((float64(budget) - need) / GiB)
	b.NeedGB, b.MarginGB, b.State = round1(need/GiB), &margin, BudgetWithin
	if need > float64(budget) {
		b.State = BudgetOver
	}
	perTok := in.Arch.kvBytesPerToken(elem)
	room := float64(budget) - float64(in.WeightsB) - in.Arch.cacheFixedBytes(elem)
	largest := ctxTokens(room / perTok)
	if in.Arch.MaxCtx > 0 {
		largest = min(largest, in.Arch.MaxCtx)
	}
	if largest = largest / 256 * 256; largest >= 512 {
		b.LargestCtx = largest
	}
}

func (b MemoryBudget) line() string {
	if b.State == BudgetUnmeasured {
		return b.Question + ": unmeasured; " + b.Reason
	}
	text := fmt.Sprintf("%s: needs %s of %s GiB, ", b.Question, trim1(b.NeedGB), trim1(b.BudgetGB))
	if b.State == BudgetOver {
		text += fmt.Sprintf("over by %s GiB", trim1(-*b.MarginGB))
	} else {
		text += fmt.Sprintf("leaves %s GiB", trim1(*b.MarginGB))
	}
	if b.LargestCtx > 0 {
		return text + fmt.Sprintf("; largest projected ctx %d", b.LargestCtx)
	}
	return text + "; no useful context fits"
}

func writeMemoryBudgets(w io.Writer, budgets []MemoryBudget, width int) {
	for _, b := range budgets {
		render.Field(w, "  "+b.Name, adviseLabelWidth, b.line(), width)
	}
	for _, b := range budgets {
		if b.State != BudgetUnmeasured {
			render.Field(w, "  note", adviseLabelWidth,
				"projections exclude runtime buffers; confirm the chosen context with --load", width)
			return
		}
	}
}
