package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The AI budget is applied when the request arrives, so AI_TIMEOUT_SECONDS set at
// boot (after routes captured the middleware) is the budget that cuts the call.
func TestAIRouteTimeoutUsesTheConfiguredBudget(t *testing.T) {
	saved := AITimeout
	t.Cleanup(func() { AITimeout = saved })

	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	})
	handler := AIRouteTimeout(slow) // mounted before the budget is configured
	AITimeout = TimeoutMiddleware(30 * time.Millisecond)

	rec := httptest.NewRecorder()
	start := time.Now()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ai/chat", nil))
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("a provider call past the AI budget: %d, want 504", rec.Code)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the call ran %s, the budget was 30ms", took)
	}
}
