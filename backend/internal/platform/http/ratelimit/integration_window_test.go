package ratelimit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIntegrationFallbackKeepsItsWindow(t *testing.T) {
	window := 10 * time.Minute
	// The fallback limiters are process-wide: a fresh suffix keeps a repeated
	// run (-count=2) from starting at the previous run's count.
	suffix := fmt.Sprintf("window-test-%d", time.Now().UnixNano())
	handler := IntegrationUserRateLimitMiddleware(nil, 1, window, suffix)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
	)
	if limiter := integrationRateLimitFallback(window); limiter.window != window {
		t.Fatalf("fallback window = %s, want %s", limiter.window, window)
	}
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/upload", nil))
	if first.Code != http.StatusNoContent {
		t.Fatalf("first status = %d", first.Code)
	}
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/upload", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
	if got := second.Header().Get("Retry-After"); got != "600" {
		t.Fatalf("Retry-After = %q, want 600", got)
	}
}
