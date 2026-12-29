package httpclient

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewTLS13TransportSetsMinimumVersion(t *testing.T) {
	tr := NewTLS13Transport()
	if tr == nil || tr.TLSClientConfig == nil {
		t.Fatal("expected transport with non-nil TLSClientConfig")
	}
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("MinVersion = %#x, want %#x (TLS 1.3)", tr.TLSClientConfig.MinVersion, tls.VersionTLS13)
	}
}

func TestEnforceTLS13DoesNotMutateCallerConfig(t *testing.T) {
	EnforceTLS13(nil)

	nilCfgTr := &http.Transport{}
	EnforceTLS13(nilCfgTr)
	if nilCfgTr.TLSClientConfig == nil || nilCfgTr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("nil TLSClientConfig not upgraded to TLS 1.3: %+v", nilCfgTr.TLSClientConfig)
	}

	callerCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	tr := &http.Transport{TLSClientConfig: callerCfg}
	EnforceTLS13(tr)
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Fatalf("transport MinVersion = %#x, want TLS 1.3", tr.TLSClientConfig.MinVersion)
	}
	if callerCfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("caller TLSClientConfig was mutated to %#x", callerCfg.MinVersion)
	}
}

func TestEnforceTLS13RejectsTLS12AndAcceptsTLS13AndLoopbackHTTP(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	})

	// Plain loopback HTTP remains completely unaffected.
	httpSrv := httptest.NewServer(okHandler)
	defer httpSrv.Close()
	httpClient := &http.Client{Transport: NewTLS13Transport()}
	resp, err := httpClient.Get(httpSrv.URL)
	if err != nil {
		t.Fatalf("plain loopback HTTP failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("loopback HTTP status = %d, want 200", resp.StatusCode)
	}

	// TLS 1.2-only server is rejected deterministically.
	tls12Srv := httptest.NewUnstartedServer(okHandler)
	tls12Srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12}
	tls12Srv.StartTLS()
	defer tls12Srv.Close()

	tls12Client := tls12Srv.Client()
	tls12Tr := tls12Client.Transport.(*http.Transport).Clone()
	EnforceTLS13(tls12Tr)
	tls12Client.Transport = tls12Tr
	if resp, err := tls12Client.Get(tls12Srv.URL); err == nil {
		resp.Body.Close()
		t.Fatal("expected TLS 1.2-only server to be rejected by TLS 1.3 transport")
	}

	// TLS 1.3 server is accepted and negotiates TLS 1.3.
	tls13Srv := httptest.NewUnstartedServer(okHandler)
	tls13Srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	tls13Srv.StartTLS()
	defer tls13Srv.Close()

	tls13Client := tls13Srv.Client()
	tls13Tr := tls13Client.Transport.(*http.Transport).Clone()
	EnforceTLS13(tls13Tr)
	tls13Client.Transport = tls13Tr
	resp, err = tls13Client.Get(tls13Srv.URL)
	if err != nil {
		t.Fatalf("TLS 1.3 server failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.TLS == nil || resp.TLS.Version != tls.VersionTLS13 {
		t.Fatalf("negotiated TLS = %v, want TLS 1.3", resp.TLS)
	}
}
