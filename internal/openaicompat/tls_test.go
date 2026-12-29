package openaicompat

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientEnforcesTLS13MinimumOnHTTPSAndKeepsLoopbackHTTP(t *testing.T) {
	probe, err := NewEndpointProbe("https://staging.example.invalid")
	if err != nil {
		t.Fatalf("NewEndpointProbe(https): %v", err)
	}
	tr, ok := probe.http.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("endpoint probe transport does not enforce TLS 1.3: %+v", probe.http.Transport)
	}

	modelsHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"qwen3:8b"}]}`)
	})

	// Plain loopback HTTP continues working without TLS.
	httpSrv := httptest.NewServer(modelsHandler)
	defer httpSrv.Close()
	loopbackClient, err := NewEndpointProbe(httpSrv.URL)
	if err != nil {
		t.Fatalf("NewEndpointProbe(loopback http): %v", err)
	}
	if !loopbackClient.Reachable(t.Context()) {
		t.Fatal("loopback HTTP endpoint probe failed")
	}

	// TLS 1.2-only HTTPS server is rejected even when its certificate is trusted.
	tls12Srv := httptest.NewUnstartedServer(modelsHandler)
	tls12Srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12}
	tls12Srv.StartTLS()
	defer tls12Srv.Close()
	tls12Client, err := newAtWithHTTP(tls12Srv.URL, CredentialsDisabled, tls12Srv.Client())
	if err != nil {
		t.Fatalf("newAtWithHTTP(tls12): %v", err)
	}
	if tls12Client.Reachable(t.Context()) {
		t.Fatal("expected TLS 1.2-only HTTPS endpoint to be rejected")
	}

	// TLS 1.3 HTTPS server succeeds when its certificate is trusted.
	tls13Srv := httptest.NewUnstartedServer(modelsHandler)
	tls13Srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	tls13Srv.StartTLS()
	defer tls13Srv.Close()
	tls13Client, err := newAtWithHTTP(tls13Srv.URL, CredentialsDisabled, tls13Srv.Client())
	if err != nil {
		t.Fatalf("newAtWithHTTP(tls13): %v", err)
	}
	if !tls13Client.Reachable(t.Context()) {
		t.Fatal("expected TLS 1.3 HTTPS endpoint to succeed")
	}
}
