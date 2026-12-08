package score

import (
	"testing"

	"github.com/blisspixel/fitr/internal/device"
)

func TestPolicyV10MonotoneNeedVerdictsAndLegacyV9Replay(t *testing.T) {
	profile := device.Profile{Name: "fixed", Gates: map[string]device.Gate{
		"structured_output": {"pass_rate_min": 0.75},
	}}
	perfect := Pool{
		Passes: 70, N: 70, Planned: 70,
		Families: []FamilyPool{
			{Family: "csv_strict", Passes: 10, N: 10, Planned: 10},
			{Family: "json_extract", Passes: 20, N: 20, Planned: 20},
			{Family: "json_object", Passes: 20, N: 20, Planned: 20},
			{Family: "json_schema", Passes: 10, N: 10, Planned: 10},
			{Family: "tool_args", Passes: 10, N: 10, Planned: 10},
		},
	}
	oneMiss := Pool{
		Passes: 69, N: 70, Planned: 70,
		Families: []FamilyPool{
			{Family: "csv_strict", Passes: 10, N: 10, Planned: 10},
			{Family: "json_extract", Passes: 19, N: 20, Planned: 20},
			{Family: "json_object", Passes: 20, N: 20, Planned: 20},
			{Family: "json_schema", Passes: 10, N: 10, Planned: 10},
			{Family: "tool_args", Passes: 10, N: 10, Planned: 10},
		},
	}

	// Policy v10: neither 70/70 nor 69/70 can invert; both stay INCONCLUSIVE at 0.75.
	v10Perfect := Score(Measured{Model: "m", Structured: perfect}, profile).Needs["structured_output"]
	v10OneMiss := Score(Measured{Model: "m", Structured: oneMiss}, profile).Needs["structured_output"]
	if v10Perfect.State != Inconclusive || v10OneMiss.State != Inconclusive {
		t.Fatalf("v10 states: perfect=%s (%s) oneMiss=%s (%s), want both INCONCLUSIVE",
			v10Perfect.State, v10Perfect.Why, v10OneMiss.State, v10OneMiss.Why)
	}

	// Legacy policy v9 replays sealed cards identically (reproducing its historical behavior).
	v9Perfect := ScoreLegacyV9(Measured{Model: "m", Structured: perfect}, profile).Needs["structured_output"]
	v9OneMiss := ScoreLegacyV9(Measured{Model: "m", Structured: oneMiss}, profile).Needs["structured_output"]
	if v9Perfect.State != Inconclusive || v9OneMiss.State != Pass {
		t.Fatalf("legacy v9 replay changed: perfect=%s oneMiss=%s, want INCONCLUSIVE / PASS",
			v9Perfect.State, v9OneMiss.State)
	}
}
