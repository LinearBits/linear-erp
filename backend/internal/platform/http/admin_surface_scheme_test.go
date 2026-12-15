package http

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestScheme_ignoresUntrustedForwardedProto(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	req.RemoteAddr = "203.0.113.9:443"
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestScheme(req); got != "http" {
		t.Fatalf("got %q want http", got)
	}
}

func TestRequestScheme_trustsProxyForwardedProto(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	req.RemoteAddr = "192.168.1.1:80"
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := requestScheme(req); got != "https" {
		t.Fatalf("got %q want https", got)
	}
}

func TestRequestScheme_tlsWins(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	req.TLS = &tls.ConnectionState{}
	req.RemoteAddr = "203.0.113.9:443"
	req.Header.Set("X-Forwarded-Proto", "http")
	if got := requestScheme(req); got != "https" {
		t.Fatalf("got %q want https", got)
	}
}
