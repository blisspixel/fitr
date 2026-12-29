// Package httpclient provides hardened HTTP transport defaults for remote
// HTTPS endpoints without affecting loopback HTTP connections.
package httpclient

import (
	"crypto/tls"
	"net/http"
)

// NewTLS13Transport returns a cloned default HTTP transport enforcing TLS 1.3
// as the minimum version for HTTPS connections. Plain loopback HTTP requests
// do not invoke TLS and remain unaffected.
func NewTLS13Transport() *http.Transport {
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr := base.Clone()
		EnforceTLS13(tr)
		return tr
	}
	return &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13},
	}
}

// EnforceTLS13 configures tr to require at least TLS 1.3 on HTTPS connections
// without mutating a caller-supplied TLSClientConfig.
func EnforceTLS13(tr *http.Transport) {
	if tr == nil {
		return
	}
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13}
		return
	}
	cfg := tr.TLSClientConfig.Clone()
	if cfg.MinVersion < tls.VersionTLS13 {
		cfg.MinVersion = tls.VersionTLS13
	}
	tr.TLSClientConfig = cfg
}
