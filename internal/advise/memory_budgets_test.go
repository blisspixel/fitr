package advise

import (
	"bytes"
	"strings"
	"testing"
)

func hostInput(available *int64) Input {
	return Input{
		Model: "m", WeightsB: 5 * GiB, HaveGB: 16, HaveSrc: HostMemorySource, SharedMemory: true,
		Ctx: 8192, Arch: llama8B(), Backend: "ollama", HostAvailableBytes: available,
		Host: &HostMemory{TotalBytes: 16 * GiB, AvailableSource: "/proc/meminfo MemAvailable", PlacementAssumed: true},
	}
}

func TestHostMemoryAnswersDedicatedAndEverydaySeparately(t *testing.T) {
	r := Evaluate(hostInput(new(int64(5 * GiB))))
	if r.Tier != Skip || r.ExitCode() != 0 {
		t.Fatalf("a host projection became a fit claim: %+v", r)
	}
	if len(r.MemoryBudgets) != 2 {
		t.Fatalf("budgets = %+v", r.MemoryBudgets)
	}
	dedicated, everyday := r.MemoryBudgets[0], r.MemoryBudgets[1]
	if dedicated.State != BudgetWithin || dedicated.NeedGB != 6 || *dedicated.MarginGB != 10 {
		t.Fatalf("dedicated = %+v", dedicated)
	}
	if everyday.State != BudgetOver || *everyday.MarginGB != -1 || everyday.LargestCtx != 0 {
		t.Fatalf("everyday = %+v", everyday)
	}
	var out bytes.Buffer
	Write(&out, r)
	text := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"dedicated if this machine does nothing else: needs 6.0 of 16.0 GiB, leaves 10.0 GiB",
		"everyday beside what is open now: needs 6.0 of 5.0 GiB, over by 1.0 GiB", "assumes CPU placement", "exclude runtime buffers",
		"past prompts in system memory, up to 8 GiB by default", "grows with use and appears in neither line"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestEverydayBudgetStaysUnmeasuredWithoutAUsableReading(t *testing.T) {
	missing := Evaluate(hostInput(nil)).MemoryBudgets[1]
	if missing.State != BudgetUnmeasured || missing.MarginGB != nil {
		t.Fatalf("missing reading = %+v", missing)
	}
	in := hostInput(new(int64(9 * GiB)))
	in.Host.AvailableReason = "this model is loaded"
	if got := Evaluate(in).MemoryBudgets[1]; got.State != BudgetUnmeasured || got.BudgetGB != 0 || got.Reason != "this model is loaded" {
		t.Fatalf("loaded model = %+v", got)
	}
	in = hostInput(new(int64(9 * GiB)))
	in.Arch = Arch{}
	if got := Evaluate(in).MemoryBudgets[0]; got.State != BudgetUnmeasured || got.NeedGB != 0 {
		t.Fatalf("unsizable architecture = %+v", got)
	}
	in = hostInput(nil)
	in.Host = nil
	if got := Evaluate(in).MemoryBudgets; got != nil {
		t.Fatalf("an accelerator machine gained host budgets: %+v", got)
	}
}

// A hybrid whose cache the artifact determines was refused before its
// projection on a host pool, though the same artifact is sized elsewhere.
func TestHostMemorySizesADeterminedHybrid(t *testing.T) {
	in := hostInput(new(int64(9 * GiB)))
	in.Arch = Arch{Name: "qwen35", Hybrid: true, Blocks: 32, Heads: 16, KVHeads: 4, Embed: 2560,
		KeyLength: 256, ValLength: 256, MaxCtx: 262144, FullAttentionInterval: 4,
		SSMInnerSize: 2048, SSMStateSize: 128, SSMConvKernel: 4, SSMGroupCount: 16, SSMGroupCountKnown: true}
	r := Evaluate(in)
	if r.KVGB <= 0 || r.MemoryBudgets[0].State != BudgetWithin {
		t.Fatalf("determined hybrid was not sized: %+v", r)
	}
}

func TestContextAboveTheDeclaredMaximumIsNamed(t *testing.T) {
	in := hostInput(new(int64(9 * GiB)))
	in.Ctx = in.Arch.MaxCtx + 1
	r := Evaluate(in)
	if r.Tier != Skip || !strings.Contains(r.Why, "the model declares") || r.NeedGB != 0 {
		t.Fatalf("report = %+v", r)
	}
	if !strings.Contains(r.MemoryBudgets[0].Reason, "declares at most") {
		t.Fatalf("budget = %+v", r.MemoryBudgets[0])
	}
}

func TestAcceleratorDoesNotCallAnUndeclaredContextCompatible(t *testing.T) {
	in := Input{WeightsB: 5 * GiB, HaveGB: 96, HaveSrc: "nvidia-smi", Arch: llama8B()}
	in.Ctx = in.Arch.MaxCtx * 2
	if r := Evaluate(in); r.Tier != Skip || !strings.Contains(r.Why, "the model declares") {
		t.Fatalf("report = %+v", r)
	}
}

func TestOtherLoadedModelsAreNamedBesideTheEverydayAnswer(t *testing.T) {
	for _, other := range []bool{false, true} {
		in := hostInput(new(int64(9 * GiB)))
		in.Ctx, in.Host.OtherModels = 8192, other
		r := Evaluate(in)
		var out strings.Builder
		Write(&out, r)
		if got := strings.Contains(out.String(), "other models are loaded now"); got != other {
			t.Fatalf("other=%v printed=%v:\n%s", other, got, out.String())
		}
		if r.MemoryBudgets[0].OtherModels || r.MemoryBudgets[1].OtherModels != other {
			t.Fatalf("budgets = %+v", r.MemoryBudgets)
		}
	}
}
