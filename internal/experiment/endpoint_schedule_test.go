package experiment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/blisspixel/fitr/internal/openaicompat"
)

type fakeEndpointClock struct {
	now   time.Time
	lagMS []int64
	call  int
}

func (c *fakeEndpointClock) Now() time.Time {
	return c.now
}

func (c *fakeEndpointClock) SleepUntil(_ context.Context, target time.Time) error {
	lag := int64(0)
	if c.call < len(c.lagMS) {
		lag = c.lagMS[c.call]
	}
	c.call++
	if target.After(c.now) {
		c.now = target
	}
	c.now = c.now.Add(time.Duration(lag) * time.Millisecond)
	return nil
}

func TestScheduledEndpointPlanBoundsAndPreview(t *testing.T) {
	base, err := NewEndpointPlan("http://127.0.0.1:8000", "demo", 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(base.ArrivalOffsetsMS) != 0 || base.SizeClass != "" {
		t.Fatalf("legacy plan should omit schedule fields: %+v", base)
	}
	plan, err := NewScheduledEndpointPlan("http://127.0.0.1:8000", "demo", 4, 10, EndpointScheduleOptions{
		SizeClass:           "mixed",
		ArrivalIntervalMS:   500,
		ScheduleSeed:        7,
		ScheduleToleranceMS: 100,
		TargetLatencyMS:     800,
	})
	if err != nil {
		t.Fatalf("NewScheduledEndpointPlan: %v", err)
	}
	if len(plan.ArrivalOffsetsMS) != 4 || plan.ArrivalOffsetsMS[0] != 0 {
		t.Fatalf("unexpected offsets: %v", plan.ArrivalOffsetsMS)
	}
	if _, err := NewScheduledEndpointPlan("http://127.0.0.1:8000", "demo", 21, 5, EndpointScheduleOptions{}); err == nil {
		t.Fatal("expected request cap (>20) rejection")
	}
	if _, err := NewScheduledEndpointPlan("http://127.0.0.1:8000", "demo", 5, 10, EndpointScheduleOptions{SizeClass: "huge"}); err == nil {
		t.Fatal("expected invalid size class rejection")
	}
}

func TestProbeEndpointMissedScheduleDisposition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"finish_reason": "stop",
				"message":       map[string]any{"role": "assistant", "content": "FITR_CHECK_01"},
			}},
		})
	}))
	defer srv.Close()

	client, err := openaicompat.NewEndpointProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := NewScheduledEndpointPlan(client.URL(), "demo", 2, 10, EndpointScheduleOptions{
		ArrivalIntervalMS:   200,
		ScheduleToleranceMS: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	clk := &fakeEndpointClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC), lagMS: []int64{0, 120}}
	rep, err := probeEndpointWithClock(context.Background(), client, "demo", plan, clk)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Disposition != "missed_schedule" || rep.ScheduleDisposition != "missed_schedule" {
		t.Fatalf("disposition=%q schedule=%q, want missed_schedule", rep.Disposition, rep.ScheduleDisposition)
	}
	if rep.Counts == nil || rep.Counts.MissedSchedule != 1 {
		t.Fatalf("counts=%+v, want missed_schedule=1", rep.Counts)
	}
	obs2 := rep.Observations[1]
	if obs2.OfferedOffsetMS == nil || obs2.DispatchedOffsetMS == nil || obs2.DispatchLagMS == nil || *obs2.DispatchLagMS != 120 {
		t.Fatalf("expected separate offered/dispatched/lag timing, got %+v", obs2)
	}
}

func endpointOutcomesTestHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	prompt := ""
	if len(req.Messages) > 0 {
		prompt = req.Messages[0].Content
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.Contains(prompt, "FITR_CHECK_01"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "FITR_CHECK_01"}}},
		})
	case strings.Contains(prompt, "FITR_CHECK_02"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "WRONG_TEXT"}}},
		})
	case strings.Contains(prompt, "FITR_CHECK_03"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": "content_filter", "message": map[string]any{"role": "assistant", "content": ""}}},
		})
	default:
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func TestProbeEndpointSeparatesCompletionsTargetsAndVerified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(endpointOutcomesTestHandler))
	defer srv.Close()

	client, err := openaicompat.NewEndpointProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := NewScheduledEndpointPlan(client.URL(), "demo", 4, 2, EndpointScheduleOptions{
		SizeClass:       "small",
		TargetLatencyMS: 1800,
	})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := ProbeEndpoint(context.Background(), client, "demo", plan)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counts == nil || rep.Counts.LatencyTargetsMet == nil {
		t.Fatalf("missing counts or latency_targets_met: %+v", rep.Counts)
	}
	if rep.Counts.Completions != 2 || *rep.Counts.LatencyTargetsMet != 2 || rep.Counts.VerifiedMatches != 1 {
		t.Fatalf("want completions=2 targets_met=2 verified=1, got %+v (targets=%d)", rep.Counts, *rep.Counts.LatencyTargetsMet)
	}
	if rep.Counts.Mismatches != 1 || rep.Counts.Refusals != 1 || rep.Counts.Timeouts != 1 {
		t.Fatalf("want mismatch=1 refusal=1 timeout=1, got %+v", rep.Counts)
	}
}
