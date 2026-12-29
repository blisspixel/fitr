package experiment

import (
	"encoding/json"
	"testing"
)

func seedToolRouteReportJSON() []byte {
	armA, armB, err := DefaultToolRoutePair("ollama", ToolRouteArmBModeOAIStream, "", nil)
	if err != nil {
		return nil
	}
	plan, err := NewToolRoutePlan(ToolRoutePlanSpec{
		Model: "qwen3:8b", Backend: "ollama", RuntimeBuild: "ollama 0.40.4",
		Context: 8192, NumPredict: 256,
		Sampling:              PromptRenderSampling{Temperature: 0, TopK: 1, Seed: 42, RepeatPenalty: 1.0, NumPredict: 256},
		ArmA:                  armA,
		ArmB:                  armB,
		Families:              []string{"tool_call"},
		InstancesPerFamily:    1,
		AAControlPairs:        0,
		McNemarAlpha:          DefaultToolRouteMcNemarAlpha,
		MinDiscordantFamilies: 1,
		Seed:                  7,
		VerifierDigest:        OutputDigest("verifier"),
		Pairs: []ToolRoutePairPlan{{
			PairID: "tool_call#1", Kind: ToolRouteKindPaired, Family: "tool_call",
			Need: "tool_calling", Instance: 1, Seed: 1, PromptSHA256: OutputDigest("prompt"),
		}},
	})
	if err != nil {
		return nil
	}
	rep, err := DeriveToolRouteReport(plan, nil)
	if err != nil {
		return nil
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return nil
	}
	return raw
}

func FuzzReplayToolRouteReport(f *testing.F) {
	if seed := seedToolRouteReportJSON(); len(seed) > 0 {
		f.Add(seed)
	}
	f.Add([]byte(`{"schema":"fitr.experiment.tool-route.report.v1"}`))
	f.Add([]byte(`{}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256<<10 {
			return
		}
		_, _ = ReplayToolRouteReport(data)
	})
}
