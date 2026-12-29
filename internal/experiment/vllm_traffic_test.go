package experiment

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClassifyVLLMWindowTraffic(t *testing.T) {
	start := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	endpoint := EndpointReport{
		Schema:  "fitr.experiment.endpoint.report.v1",
		Plan:    EndpointPlan{Digest: "sha256:1111111111111111111111111111111111111111111111111111111111111111"},
		Started: start,
		Observations: []EndpointObservation{
			{Request: 1, DurationMS: 500, Outcome: "matched"},
			{Request: 2, DurationMS: 500, Outcome: "matched"},
			{Request: 3, DurationMS: 500, Outcome: "matched"},
		},
	}
	beforeAt := start.Add(-2 * time.Second)
	afterAt := start.Add(5 * time.Second)

	t.Run("extra completions -> foreign_traffic_observed", func(t *testing.T) {
		inc := uint64(5)
		rep := VLLMCounterReport{Observations: []VLLMCounterObservation{
			{Metric: "vllm:request_success_total", State: "net_change", NetIncrease: &inc},
		}}
		tr := ClassifyVLLMWindowTraffic(rep, endpoint, endpoint.Plan.Digest, beforeAt, afterAt)
		if tr.State != "foreign_traffic_observed" || tr.PerRequestAttribution != "unresolved" {
			t.Fatalf("got %+v, want foreign_traffic_observed and unresolved attribution", tr)
		}
	})

	t.Run("exact count match -> unknown (never claims isolation)", func(t *testing.T) {
		inc := uint64(3)
		rep := VLLMCounterReport{Observations: []VLLMCounterObservation{
			{Metric: "vllm:request_success_total", State: "net_change", NetIncrease: &inc},
		}}
		tr := ClassifyVLLMWindowTraffic(rep, endpoint, endpoint.Plan.Digest, beforeAt, afterAt)
		if tr.State != "unknown" || tr.PerRequestAttribution != "unresolved" {
			t.Fatalf("got %+v, want unknown", tr)
		}
	})

	t.Run("late window does not bracket probe -> unknown", func(t *testing.T) {
		inc := uint64(10)
		rep := VLLMCounterReport{Observations: []VLLMCounterObservation{
			{Metric: "vllm:request_success_total", State: "net_change", NetIncrease: &inc},
		}}
		tr := ClassifyVLLMWindowTraffic(rep, endpoint, endpoint.Plan.Digest, start.Add(1*time.Second), afterAt)
		if tr.State != "unknown" || !strings.Contains(tr.Reason, "bracket") {
			t.Fatalf("got %+v, want unknown bracketing reason", tr)
		}
	})

	t.Run("mismatched plan digest -> plan_mismatch", func(t *testing.T) {
		inc := uint64(3)
		rep := VLLMCounterReport{Observations: []VLLMCounterObservation{
			{Metric: "vllm:request_success_total", State: "net_change", NetIncrease: &inc},
		}}
		tr := ClassifyVLLMWindowTraffic(rep, endpoint, "sha256:2222222222222222222222222222222222222222222222222222222222222222", beforeAt, afterAt)
		if tr.State != "plan_mismatch" {
			t.Fatalf("got %+v, want plan_mismatch", tr)
		}
	})
}

func TestScrapeVLLMMetricsBoundsAndSecurity(t *testing.T) {
	if _, err := ScrapeVLLMMetrics(context.Background(), "http://example.com/metrics", "", time.Second); err == nil {
		t.Fatal("expected non-loopback HTTP rejection")
	}
	if _, err := ScrapeVLLMMetrics(context.Background(), "http://user:pass@127.0.0.1:8000/metrics", "", time.Second); err == nil {
		t.Fatal("expected URL credential rejection")
	}

	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer redir.Close()
	if _, err := ScrapeVLLMMetrics(context.Background(), redir.URL, "secret", time.Second); err == nil {
		t.Fatal("expected redirect refusal")
	}

	var gotAuth string
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("# EOF\n"))
	}))
	defer okSrv.Close()
	body, err := ScrapeVLLMMetrics(context.Background(), okSrv.URL, "metrics-only-token", time.Second)
	if err != nil || string(body) != "# EOF\n" || gotAuth != "Bearer metrics-only-token" {
		t.Fatalf("scrape err=%v body=%q auth=%q", err, string(body), gotAuth)
	}

	tr, ok := vllmScrapeHTTPClient(time.Second).Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("vllm scrape transport does not enforce TLS 1.3 minimum: %+v", tr)
	}
}
