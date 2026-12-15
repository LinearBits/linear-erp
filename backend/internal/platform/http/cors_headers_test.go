package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func corsTestHandler() http.Handler {
	return CommonMiddleware(MiddlewareConfig{
		CORSOrigins:   []string{"https://erp.example.com"},
		IsDevelopment: false,
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
}

// The web app sends these headers on its API calls (POS login channel, auth
// surface, API version, break-glass, POS device fingerprint). A preflight that
// names a header missing from the allow-list is refused, which blocks the call
// whenever the browser talks to the API cross-origin.
func TestCommonMiddleware_PreflightAllowsTheWebAppHeaders(t *testing.T) {
	requested := "authorization,content-type,x-login-channel,x-requested-with,x-auth-surface,x-api-version," +
		"cache-control,x-connectivity-probe,x-break-glass,x-break-glass-reason,x-pos-device-fingerprint," +
		"x-company-id,x-tenant-id,idempotency-key"
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/entities/Product", nil)
	req.Header.Set("Origin", "https://erp.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", requested)
	rec := httptest.NewRecorder()
	corsTestHandler().ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://erp.example.com" {
		t.Fatalf("preflight refused (Access-Control-Allow-Origin = %q)", got)
	}
	allowed := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers"))
	for _, h := range strings.Split(requested, ",") {
		if !strings.Contains(allowed, h) {
			t.Fatalf("header %q not allowed: %q", h, allowed)
		}
	}
}

// The web app reads Retry-After to time its retry after a 429 and Date to warn
// about a wrong device clock; a cross-origin response hides every header that
// is not exposed.
func TestCommonMiddleware_ExposesRetryAfter(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	req.Header.Set("Origin", "https://erp.example.com")
	rec := httptest.NewRecorder()
	corsTestHandler().ServeHTTP(rec, req)

	exposed := strings.ToLower(strings.Join(rec.Header().Values("Access-Control-Expose-Headers"), ","))
	for _, h := range []string{"retry-after", "date", "x-request-id", "idempotent-replayed"} {
		if !strings.Contains(exposed, h) {
			t.Fatalf("%s is not exposed to cross-origin callers: %q", h, exposed)
		}
	}
}
