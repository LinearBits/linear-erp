package http

import (
	"net/http"
	"testing"
)

func TestClientIPWithTrustedProxies_HonorsHopCount(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	// Exactly one client hop plus the trusted proxy. Extra hops are ignored.
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")

	got := ClientIPWithTrustedProxies(r, 1)
	if got != "198.51.100.7" {
		t.Fatalf("expected hop-count resolution 198.51.100.7, got %q", got)
	}
}

func TestClientIPWithTrustedProxies_IgnoresAlternateHeaders(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.8")
	// An attacker-injected alternate header must NOT steer the key when a
	// trusted-proxy count is configured.
	r.Header.Set("CF-Connecting-IP", "1.2.3.4")
	r.Header.Set("X-Real-IP", "5.6.7.8")

	got := ClientIPWithTrustedProxies(r, 1)
	if got != "203.0.113.5" {
		t.Fatalf("expected 203.0.113.5 from XFF, got %q", got)
	}
}

func TestClientIPWithTrustedProxies_FallsBackWhenZero(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.9:5555"
	got := ClientIPWithTrustedProxies(r, 0)
	if got != ClientIP(r) {
		t.Fatalf("zero trusted proxies must fall back to ClientIP; got %q want %q", got, ClientIP(r))
	}
}
