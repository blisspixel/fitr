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
	Schema         string `json:"schema"`
	Protocol       string `json:"protocol"`
	Digest         string `json:"plan_sha256"`
	Requests       int    `json:"requests"`
	TimeoutSeconds int    `json:"request_timeout_seconds"`
	OutputCap      int    `json:"max_output_tokens_per_request"`
}

func NewEndpointPlan(endpoint, model string, requests, timeoutSeconds int) (EndpointPlan, error) {
	if requests < 1 || requests > 20 || timeoutSeconds < 1 || timeoutSeconds > 30 || requests*timeoutSeconds > 120 {
		return EndpointPlan{}, errors.New("use 1 to 20 requests, a 1 to 30 second deadline, and at most 120 seconds in total")
	}
	plan := EndpointPlan{
		Schema: "fitr.experiment.endpoint.plan.v1", Protocol: endpointProtocol,
		Requests: requests, TimeoutSeconds: timeoutSeconds, OutputCap: endpointOutputCap,
	}
	digest, err := factorDigest("endpoint", struct {
		Endpoint string
		Model    string
		Plan     EndpointPlan
	}{endpoint, model, plan})
	plan.Digest = digest
	return plan, err
}

type EndpointObservation struct {
	Request    int    `json:"request"`
	DurationMS int64  `json:"request_duration_ms"`
	Outcome    string `json:"outcome"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

type EndpointReport struct {
	Schema       string                `json:"schema"`
	Plan         EndpointPlan          `json:"plan"`
	Started      time.Time             `json:"started_at"`
	Disposition  string                `json:"disposition"`
	Observations []EndpointObservation `json:"observations"`
}

func ProbeEndpoint(ctx context.Context, client *openaicompat.Client, model string, plan EndpointPlan) (EndpointReport, error) {
	expected, err := NewEndpointPlan(client.URL(), model, plan.Requests, plan.TimeoutSeconds)
	if err != nil || plan != expected {
		return EndpointReport{}, errors.New("endpoint probe plan does not match this route")
	}
	report := EndpointReport{
		Schema: "fitr.experiment.endpoint.report.v1", Plan: plan,
		Started: time.Now().UTC(), Disposition: "passed",
		Observations: make([]EndpointObservation, 0, plan.Requests),
	}
	for number := 1; number <= plan.Requests; number++ {
		if ctx.Err() != nil {
			return EndpointReport{}, ctx.Err()
		}
		observation := probeEndpointRequest(ctx, client, model, plan, number)
		if ctx.Err() != nil {
			return EndpointReport{}, ctx.Err()
		}
		report.Observations = append(report.Observations, observation)
		switch observation.Outcome {
		case "matched":
		case "mismatched":
			if report.Disposition == "passed" {
				report.Disposition = "failed"
			}
		default:
			report.Disposition = "unresolved"
		}
	}
	return report, nil
}

func probeEndpointRequest(ctx context.Context, client *openaicompat.Client, model string, plan EndpointPlan, number int) EndpointObservation {
	marker := fmt.Sprintf("FITR_CHECK_%02d", number)
	messages := []ollama.Message{{Role: "user", Content: "Reply with exactly " + marker + ". Do not include any other text."}}
	request, cancel := context.WithTimeout(ctx, time.Duration(plan.TimeoutSeconds)*time.Second)
	defer cancel()
	start := time.Now()
	reply, metrics, err := client.Chat(request, model, messages, nil, ollama.Deterministic(plan.OutputCap, 0))
	obs := EndpointObservation{Request: number, DurationMS: time.Since(start).Milliseconds()}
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
