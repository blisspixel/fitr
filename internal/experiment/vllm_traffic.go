package experiment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/httpclient"
)

const (
	defaultVLLMScrapeTimeout = 10 * time.Second
	maxVLLMScrapeTimeout     = 30 * time.Second
)

// VLLMWindowTraffic classifies aggregate vLLM counter deltas against one sealed
// endpoint probe report. Classification is strictly one-directional: excess
// completions prove foreign traffic occurred in the window, while matching
// totals remain "unknown" because aggregate counters cannot prove isolation or
// per-request engine attribution.
type VLLMWindowTraffic struct {
	EndpointPlanSHA256    string  `json:"endpoint_plan_sha256,omitempty"`
	ClientDispatched      int     `json:"client_dispatched"`
	EngineSuccessDelta    *uint64 `json:"engine_success_delta,omitempty"`
	State                 string  `json:"state"`
	PerRequestAttribution string  `json:"per_request_attribution"`
	Reason                string  `json:"reason"`
}

func ClassifyVLLMWindowTraffic(report VLLMCounterReport, endpoint EndpointReport,
	expectedPlanSHA string, beforeAt, afterAt time.Time) VLLMWindowTraffic {
	out := VLLMWindowTraffic{
		EndpointPlanSHA256:    endpoint.Plan.Digest,
		ClientDispatched:      len(endpoint.Observations),
		State:                 "unknown",
		PerRequestAttribution: "unresolved",
	}
	if endpoint.Schema != "fitr.experiment.endpoint.report.v1" || endpoint.Plan.Digest == "" {
		out.Reason = "endpoint report is missing schema or sealed plan_sha256"
		return out
	}
	if expectedPlanSHA != "" && expectedPlanSHA != endpoint.Plan.Digest {
		out.State = "plan_mismatch"
		out.Reason = "endpoint report plan_sha256 does not match declared endpoint plan"
		return out
	}
	probeEnd := estimateEndpointProbeEnd(endpoint)
	if beforeAt.After(endpoint.Started) || afterAt.Before(probeEnd) {
		out.Reason = "scrape window does not bracket the endpoint probe"
		return out
	}
	total, complete := sumVLLMSuccessIncreases(report.Observations)
	if !complete {
		out.Reason = "vllm:request_success_total series incomplete, missing, or reset across window"
		return out
	}
	out.EngineSuccessDelta = &total
	if total > uint64(len(endpoint.Observations)) {
		out.State = "foreign_traffic_observed"
		out.Reason = fmt.Sprintf(
			"engine recorded %d completions across window while probe dispatched %d request(s); foreign traffic occurred",
			total, len(endpoint.Observations))
		return out
	}
	out.Reason = fmt.Sprintf(
		"engine recorded %d completion(s) for %d dispatched probe request(s); aggregate counters cannot prove isolation or per-request attribution",
		total, len(endpoint.Observations))
	return out
}

func estimateEndpointProbeEnd(endpoint EndpointReport) time.Time {
	var totalMS int64
	var maxEndMS int64
	hasSchedule := false
	for _, obs := range endpoint.Observations {
		if obs.DurationMS > 0 {
			totalMS += obs.DurationMS
		}
		if obs.DispatchedOffsetMS != nil {
			hasSchedule = true
			end := *obs.DispatchedOffsetMS + max(obs.DurationMS, 0)
			if end > maxEndMS {
				maxEndMS = end
			}
		}
	}
	if hasSchedule && maxEndMS > 0 {
		return endpoint.Started.Add(time.Duration(maxEndMS) * time.Millisecond)
	}
	return endpoint.Started.Add(time.Duration(totalMS) * time.Millisecond)
}

func sumVLLMSuccessIncreases(observations []VLLMCounterObservation) (uint64, bool) {
	var total uint64
	sawSuccess := false
	for _, obs := range observations {
		if obs.Metric != "vllm:request_success_total" {
			continue
		}
		sawSuccess = true
		if obs.State != "net_change" || obs.NetIncrease == nil {
			return 0, false
		}
		if *obs.NetIncrease > maxVLLMCount-total {
			return 0, false
		}
		total += *obs.NetIncrease
	}
	return total, sawSuccess
}

// ScrapeVLLMMetrics performs one bounded, read-only GET against an explicitly
// approved Prometheus metrics endpoint. Redirects are refused, credentials are
// rejected in URLs, and responses larger than VLLMScrapeLimit fail closed.
func ScrapeVLLMMetrics(ctx context.Context, rawURL, bearerToken string, timeout time.Duration) ([]byte, error) {
	parsed, err := validateVLLMMetricsURL(rawURL)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = defaultVLLMScrapeTimeout
	}
	if timeout > maxVLLMScrapeTimeout {
		timeout = maxVLLMScrapeTimeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/plain; version=0.0.4")
	if tok := strings.TrimSpace(bearerToken); tok != "" {
		if strings.ContainsAny(tok, "\r\n") {
			return nil, errors.New("metrics bearer token contains control characters")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	client := vllmScrapeHTTPClient(timeout)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metrics endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(&io.LimitedReader{R: resp.Body, N: VLLMScrapeLimit + 1})
	if err != nil {
		return nil, err
	}
	if len(body) > VLLMScrapeLimit {
		return nil, fmt.Errorf("vLLM scrape exceeds %d bytes", VLLMScrapeLimit)
	}
	return body, nil
}

func validateVLLMMetricsURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("metrics URL must be HTTPS or loopback HTTP without embedded credentials")
	}
	switch u.Scheme {
	case "https":
	case "http":
		host := strings.ToLower(u.Hostname())
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, errors.New("plain HTTP metrics scrape is allowed only on loopback")
		}
	default:
		return nil, errors.New("metrics URL scheme must be https or loopback http")
	}
	return u, nil
}

func vllmScrapeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: httpclient.NewTLS13Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are refused for metrics scrapes")
		},
	}
}
