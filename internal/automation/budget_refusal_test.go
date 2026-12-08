package automation

import (
	"strings"
	"testing"
	"time"
)

func TestAutoBatteryBudgetRefusalNamesMinimumLimitsAndShortlist(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	plan := Plan{
		Schema:                     PlanSchema,
		PointRequests:              150,
		PointRequestedOutputTokens: 60000,
		Limits: Limits{
			MaxPoints:                8,
			MaxRequests:              600,    // funds 2 candidates (600), not 3 (900)
			MaxRequestedOutputTokens: 250000, // funds 2 candidates (240000), not 3 (360000)
			WallSeconds:              3600,
			ConfirmationWallSeconds:  1200,
		},
		Candidates: []Candidate{
			{ID: "c1", Model: "m1:latest", ArtifactDigest: "sha256:" + strings.Repeat("1", 64), ModelConfigurationSHA256: "sha256:" + strings.Repeat("a", 64)},
			{ID: "c2", Model: "m2:latest", ArtifactDigest: "sha256:" + strings.Repeat("2", 64), ModelConfigurationSHA256: "sha256:" + strings.Repeat("b", 64)},
			{ID: "c3", Model: "m3:latest", ArtifactDigest: "sha256:" + strings.Repeat("3", 64), ModelConfigurationSHA256: "sha256:" + strings.Repeat("c", 64)},
		},
		CreatedAt: now.Format(time.RFC3339Nano),
		ExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano),
	}
	err := plan.validateLimits()
	if err == nil {
		t.Fatal("expected budget refusal for 3-candidate plan under default-like limits")
	}
	msg := err.Error()
	for _, want := range []string{
		"auto limits must fund the complete exploration and confirmation schedules before inference",
		"--max-points 6",
		"--max-requests 900",
		"--max-requested-output-tokens 360000",
		"current limits fund up to 2 candidates",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("refusal %q missing %q", msg, want)
		}
	}
}

func TestAutoContextScheduleBudgetRefusalNamesMinimumLimits(t *testing.T) {
	spec := documentFloorRole(4096)
	tasks := feasibilityTasks(t)
	starved := FeasibilitySchedule{
		Candidates: 3,
		Tiers:      []int{2048, 4096},
		Limits: Limits{
			MaxPoints:                8,
			MaxRequests:              200,
			MaxRequestedOutputTokens: 10000,
		},
	}
	err := ValidateFeasibilitySchedule(spec, tasks, 3, 4096, starved)
	if err == nil {
		t.Fatal("expected context schedule refusal")
	}
	msg := err.Error()
	for _, want := range []string{
		"auto limits must fund the battery and context schedule for exploration and confirmation",
		"--max-points 6",
		"--max-requests",
		"--max-requested-output-tokens",
		"current limits fund fewer than 2 candidates",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("context refusal %q missing %q", msg, want)
		}
	}
}
