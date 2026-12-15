package interviewcanvas

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWSCheckOrigin_MatchesHostNotSubstring(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &Handler{corsOrigins: []string{"https://app.example.com", "http://localhost:5173"}}
	for origin, want := range map[string]bool{
		"https://app.example.com":        true,
		"http://localhost:5173":          true,
		"http://localhost.attacker.com":  false,
		"https://127.0.0.1.attacker.com": false,
		"http://localhost:9999":          false,
		"":                               false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/ws", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if got := h.wsCheckOrigin(r); got != want {
			t.Errorf("origin %q allowed=%v, want %v", origin, got, want)
		}
	}
}

func TestWSCheckOriginDevelopmentLoopback(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	h := &Handler{corsOrigins: []string{"https://app.example.com"}}
	for origin, want := range map[string]bool{
		"http://localhost:9999":              true,
		"http://localhost.attacker.com:9999": false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/ws", nil)
		r.Header.Set("Origin", origin)
		if got := h.wsCheckOrigin(r); got != want {
			t.Errorf("origin %q allowed=%v, want %v", origin, got, want)
		}
	}
}

func isTimeout(err error) bool {
	type timeout interface{ Timeout() bool }
	t, ok := err.(timeout)
	return ok && t.Timeout()
}
