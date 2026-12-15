package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A form's limit is its own bucket per client address: the fourth submission in
// the window is refused, another address is not, and another form is not.
func TestPublicFormRateLimit_OwnBucketPerAddress(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
	demo := PublicFormRateLimitMiddleware(nil, "demo_request_test", 3, time.Minute)(ok)
	other := PublicFormRateLimitMiddleware(nil, "other_form_test", 3, time.Minute)(ok)

	send := func(h http.Handler, addr string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/demo-request", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 1; i <= 3; i++ {
		if code := send(demo, "203.0.113.7:4000"); code != http.StatusAccepted {
			t.Fatalf("submission %d: got %d, want 202", i, code)
		}
	}
	if code := send(demo, "203.0.113.7:4001"); code != http.StatusTooManyRequests {
		t.Fatalf("fourth submission from the same address: got %d, want 429", code)
	}
	if code := send(demo, "203.0.113.8:4000"); code != http.StatusAccepted {
		t.Fatalf("another address: got %d, want 202", code)
	}
	if code := send(other, "203.0.113.7:4000"); code != http.StatusAccepted {
		t.Fatalf("another form from the limited address: got %d, want 202", code)
	}
}
