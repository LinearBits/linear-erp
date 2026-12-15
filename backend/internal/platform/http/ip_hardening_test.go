package http

import (
	"net/http"
	"testing"
)

func TestClientIP_DoesNotWalkPastInvalidOrPrivateHopIntoSpoofedHeaders(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:4321"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.9")
	r.Header.Set("CF-Connecting-IP", "8.8.8.8")
	r.Header.Set("True-Client-IP", "9.9.9.9")

	if got := ClientIP(r); got != "10.0.0.9" {
		t.Fatalf("ClientIP walked past rightmost hop: got %q, want 10.0.0.9", got)
	}

	r2, _ := http.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = "127.0.0.1:4321"
	r2.Header.Set("X-Forwarded-For", "1.2.3.4, not-an-ip")
	if got := ClientIP(r2); got != "127.0.0.1" {
		t.Fatalf("ClientIP walked past invalid hop: got %q, want 127.0.0.1", got)
	}

	r3, _ := http.NewRequest(http.MethodGet, "/", nil)
	r3.RemoteAddr = "127.0.0.1:4321"
	r3.Header.Set("CF-Connecting-IP", "8.8.8.8")
	if got := ClientIP(r3); got != "127.0.0.1" {
		t.Fatalf("ClientIP trusted spoofable CF-Connecting-IP: got %q, want 127.0.0.1", got)
	}
}

func TestClientIPWithTrustedProxies_ZeroIgnoresForwardedHeadersEvenOnLoopback(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:4321"
	r.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.8")
	r.Header.Set("X-Real-IP", "1.1.1.1")

	if got := ClientIPWithTrustedProxies(r, 0); got != "127.0.0.1" {
		t.Fatalf("zero trusted proxies should ignore forwarded headers, got %q", got)
	}
}
