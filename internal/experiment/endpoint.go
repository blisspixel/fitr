package experiment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/openaicompat"
)

const (
	endpointProtocol  = "exact-marker-chat.v1"
	endpointOutputCap = 32
)

type EndpointPlan struct {
	Schema              string  `json:"schema"`
	Protocol            string  `json:"protocol"`
	Digest              string  `json:"plan_sha256"`
	Requests            int     `json:"requests"`
	TimeoutSeconds      int     `json:"request_timeout_seconds"`
	OutputCap           int     `json:"max_output_tokens_per_request"`
	SizeClass           string  `json:"size_class,omitempty"`
	ArrivalIntervalMS   int64   `json:"arrival_interval_ms,omitempty"`
	ScheduleSeed        int64   `json:"schedule_seed,omitempty"`
	ScheduleToleranceMS int64   `json:"schedule_tolerance_ms,omitempty"`
	ArrivalOffsetsMS    []int64 `json:"arrival_offsets_ms,omitempty"`
	TargetTTFTMS        int64   `json:"target_ttft_ms,omitempty"`
	TargetLatencyMS     int64   `json:"target_latency_ms,omitempty"`
}

func NewEndpointPlan(endpoint, model string, requests, timeoutSeconds int) (EndpointPlan, error) {
	return NewScheduledEndpointPlan(endpoint, model, requests, timeoutSeconds, EndpointScheduleOptions{})
}

type EndpointObservation struct {
	Request            int    `json:"request"`
	SizeClass          string `json:"size_class,omitempty"`
	OfferedOffsetMS    *int64 `json:"offered_offset_ms,omitempty"`
	DispatchedOffsetMS *int64 `json:"dispatched_offset_ms,omitempty"`
	DispatchLagMS      *int64 `json:"dispatch_lag_ms,omitempty"`
	MissedSchedule     bool   `json:"missed_schedule,omitempty"`
	DurationMS         int64  `json:"request_duration_ms"`
	TTFTMS             *int64 `json:"ttft_ms,omitempty"`
	LatencyTargetMet   *bool  `json:"latency_target_met,omitempty"`
	Outcome            string `json:"outcome"`
	HTTPStatus         int    `json:"http_status,omitempty"`
}

// EndpointOutcomeCounts separates completions, latency targets met, and
// verified exact-marker outcomes so server completion never masquerades as
// verified task success or on-time delivery.
type EndpointOutcomeCounts struct {
	Evaluated         int  `json:"evaluated"`
	Completions       int  `json:"completions"`
	LatencyTargetsMet *int `json:"latency_targets_met,omitempty"`
	VerifiedMatches   int  `json:"verified_matches"`
	MissedSchedule    int  `json:"missed_schedule,omitempty"`
	Timeouts          int  `json:"timeouts,omitempty"`
	Refusals          int  `json:"refusals,omitempty"`
	Mismatches        int  `json:"mismatches,omitempty"`
	Errors            int  `json:"errors,omitempty"`
}

type EndpointReport struct {
	Schema              string                 `json:"schema"`
	Plan                EndpointPlan           `json:"plan"`
	Started             time.Time              `json:"started_at"`
	Disposition         string                 `json:"disposition"`
	ScheduleDisposition string                 `json:"schedule_disposition,omitempty"`
	Counts              *EndpointOutcomeCounts `json:"counts,omitempty"`
	Observations        []EndpointObservation  `json:"observations"`
}

func ProbeEndpoint(ctx context.Context, client *openaicompat.Client, model string, plan EndpointPlan) (EndpointReport, error) {
	return probeEndpointWithClock(ctx, client, model, plan, realEndpointClock{})
}

func probeEndpointWithClock(ctx context.Context, client *openaicompat.Client, model string, plan EndpointPlan, clk endpointClock) (EndpointReport, error) {
	if err := validateEndpointPlanForRoute(client.URL(), model, plan); err != nil {
		return EndpointReport{}, err
	}
	started := clk.Now().UTC()
	report := EndpointReport{
		Schema: "fitr.experiment.endpoint.report.v1", Plan: plan,
		Started: started, Disposition: "passed",
		Observations: make([]EndpointObservation, 0, plan.Requests),
	}
	hasSchedule := len(plan.ArrivalOffsetsMS) > 0
	for number := 1; number <= plan.Requests; number++ {
		if ctx.Err() != nil {
			return EndpointReport{}, ctx.Err()
		}
		var offeredMS, dispatchedMS, lagMS *int64
		var missed bool
		if hasSchedule {
			off := plan.ArrivalOffsetsMS[number-1]
			offeredMS = &off
			targetAt := started.Add(time.Duration(off) * time.Millisecond)
			if err := clk.SleepUntil(ctx, targetAt); err != nil {
				return EndpointReport{}, err
			}
			disp := clk.Now().Sub(started).Milliseconds()
			if disp < 0 {
				disp = 0
			}
			lag := disp - off
			if lag < 0 {
				lag = 0
			}
			dispatchedMS, lagMS = &disp, &lag
			if plan.ScheduleToleranceMS > 0 && lag > plan.ScheduleToleranceMS {
				missed = true
			}
		}
		sizeClass := resolveEndpointRequestSizeClass(plan.SizeClass, plan.ScheduleSeed, number)
		observation := probeEndpointRequest(ctx, client, model, plan, number, sizeClass, clk)
		if ctx.Err() != nil {
			return EndpointReport{}, ctx.Err()
		}
		observation.SizeClass = sizeClass
		observation.OfferedOffsetMS = offeredMS
		observation.DispatchedOffsetMS = dispatchedMS
		observation.DispatchLagMS = lagMS
		observation.MissedSchedule = missed
		applyEndpointTargets(&observation, plan)
		report.Observations = append(report.Observations, observation)
	}
	finalizeEndpointReport(&report)
	return report, nil
}

func probeEndpointRequest(ctx context.Context, client *openaicompat.Client, model string, plan EndpointPlan, number int, sizeClass string, clk endpointClock) EndpointObservation {
	marker := fmt.Sprintf("FITR_CHECK_%02d", number)
	prompt := endpointMarkerPrompt(marker, sizeClass)
	messages := []ollama.Message{{Role: "user", Content: prompt}}
	request, cancel := context.WithTimeout(ctx, time.Duration(plan.TimeoutSeconds)*time.Second)
	defer cancel()
	start := clk.Now()
	reply, metrics, err := client.Chat(request, model, messages, nil, ollama.Deterministic(plan.OutputCap, 0))
	obs := EndpointObservation{Request: number, DurationMS: clk.Now().Sub(start).Milliseconds()}
	if metrics.TTFTSeconds > 0 {
		ttft := int64(metrics.TTFTSeconds * 1000)
		obs.TTFTMS = &ttft
	}
	var apiErr *openaicompat.APIError
	switch {
	case err != nil && errors.Is(request.Err(), context.DeadlineExceeded):
		obs.Outcome = "timeout"
	case errors.As(err, &apiErr):
		obs.Outcome, obs.HTTPStatus = "endpoint_error", apiErr.StatusCode
	case err != nil:
		obs.Outcome = "protocol_or_transport_error"
	case metrics.ExplicitRefusal || metrics.DoneReason == "content_filter":
		obs.Outcome = "refused"
	case metrics.Truncated || metrics.DoneReason != "stop":
		obs.Outcome = "incomplete"
	case len(reply.ToolCalls) != 0 || strings.TrimSpace(reply.Content) != marker:
		obs.Outcome = "mismatched"
	default:
		obs.Outcome = "matched"
	}
	return obs
}
