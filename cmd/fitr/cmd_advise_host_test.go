package main

import (
	"context"
	"strings"
	"testing"

	"github.com/blisspixel/fitr/internal/advise"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/ollama"
)

func TestHostMemoryAssumptionIsLimitedToUnmeasuredLinuxAccelerators(t *testing.T) {
	previous := systemMemoryAvailable
	systemMemoryAvailable = func(context.Context) (int64, string, bool) { return 7 << 30, "test", true }
	t.Cleanup(func() { systemMemoryAvailable = previous })
	for _, tc := range []struct {
		name, goos    string
		fp            device.Fingerprint
		host, assumed bool
	}{
		{"cold CPU laptop", "linux", device.Fingerprint{GPU: "unknown", RAMGb: 15}, true, true},
		{"observed CPU placement", "linux", device.Fingerprint{GPU: "unknown", RAMGb: 15, InferenceDevice: "CPU"}, true, false},
		{"other systems keep the gap", "windows", device.Fingerprint{GPU: "unknown", RAMGb: 15}, false, false},
		{"observed GPU without a budget", "linux", device.Fingerprint{GPU: "unknown", RAMGb: 15, InferenceDevice: "GPU 100%"}, false, false},
		{"measured accelerator", "linux", device.Fingerprint{GPU: "NVIDIA RTX 4090", RAMGb: 64, VRAMGb: 24, VRAMSource: "nvidia-smi"}, false, false},
		{"refused shared carveout", "linux", device.Fingerprint{GPU: "AMD Radeon 780M", RAMGb: 64, VRAMGb: 2, VRAMSource: "drm sysfs"}, false, false},
		{"no RAM reading", "linux", device.Fingerprint{GPU: "unknown"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := advise.Input{HaveGB: 3, HaveSrc: "before"}
			applyHostMemory(t.Context(), &in, tc.fp, tc.goos)
			if (in.Host != nil) != tc.host {
				t.Fatalf("host = %+v, want %v", in.Host, tc.host)
			}
			if !tc.host {
				if in.HaveGB != 3 || in.HaveSrc != "before" || in.HostAvailableBytes != nil {
					t.Fatalf("an unrelated budget changed: %+v", in)
				}
				return
			}
			if in.Host.PlacementAssumed != tc.assumed || in.HaveGB != 15 || *in.HostAvailableBytes != 7<<30 {
				t.Fatalf("host input = %+v", in)
			}
			noteLoadedModels(&in, []ollama.RunningModel{{Name: "other"}}, "m")
			if in.Host.AvailableReason != "" {
				t.Fatal("another model withheld this model's reading")
			}
			noteLoadedModels(&in, []ollama.RunningModel{{Name: "m"}}, "m")
			if in.Host.AvailableReason == "" {
				t.Fatal("a loaded model was charged twice")
			}
		})
	}
}

func TestSuggestSeparatesEverydayFromWholeMachine(t *testing.T) {
	previous := systemMemoryAvailable
	systemMemoryAvailable = func(context.Context) (int64, string, bool) { return 6 << 30, "test", true }
	t.Cleanup(func() { systemMemoryAvailable = previous })
	fp := device.Fingerprint{GPU: "unknown", RAMGb: 15}
	plan := hostSuggestion(t.Context(), planSuggestion(fp, 0), fp, "linux")
	if plan.Kind != "host" || plan.Budget != 6 || plan.Total != 15 || !strings.Contains(plan.budgetLine(), "6.0 GiB available now of 15.0 GiB") {
		t.Fatalf("plan = %+v (%s)", plan, plan.budgetLine())
	}
	for size, want := range map[int64]string{3 << 30: "", 8 << 30: "closing applications may help", 17 << 30: "also exceed"} {
		if got := plan.wholeMachineNote(size); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Fatalf("%d bytes = %q, want %q", size, got, want)
		}
	}
	if got := hostSuggestion(t.Context(), planSuggestion(fp, 4), fp, "linux"); got.Kind != "ceiling" || got.wholeMachineNote(8<<30) != "" {
		t.Fatalf("operator ceiling changed: %+v", got)
	}
}
