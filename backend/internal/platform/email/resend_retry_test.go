package email

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
)

// resendAt returns a sender whose API calls go to a local server answering
// with the given statuses in turn (the last one repeats).
func resendAt(t *testing.T, statuses ...int) (*ResendSender, func() (calls int, keys []string)) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls int
		keys  []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		status := statuses[min(calls, len(statuses)-1)]
		calls++
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"id":"msg_1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":"nope"}`))
	}))
	t.Cleanup(srv.Close)
	s := NewResendSender("re_test", "noreply@example.test")
	base, _ := url.Parse(srv.URL + "/")
	s.client.BaseURL = base
	return s, func() (int, []string) {
		mu.Lock()
		defer mu.Unlock()
		return calls, append([]string(nil), keys...)
	}
}

func TestResendRetriesPassingFailuresWithOneIdempotencyKey(t *testing.T) {
	for _, first := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusBadGateway} {
		s, seen := resendAt(t, first, first, http.StatusOK)
		id, err := s.SendMessage(context.Background(), Message{To: []string{"a@example.test"}, Subject: "Hi", HTML: "<p>x</p>"})
		if err != nil || id != "msg_1" {
			t.Fatalf("status %d twice then 200: id=%q err=%v", first, id, err)
		}
		calls, keys := seen()
		if calls != 3 {
			t.Fatalf("status %d: %d calls, want 3", first, calls)
		}
		if keys[0] == "" || keys[0] != keys[1] || keys[1] != keys[2] {
			t.Fatalf("every attempt must carry the same idempotency key, got %v", keys)
		}
	}
}

func TestResendDoesNotRetryARefusedMessage(t *testing.T) {
	for _, status := range []int{http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusForbidden} {
		s, seen := resendAt(t, status)
		if err := s.Send(context.Background(), "a@example.test", "Hi", "<p>x</p>"); err == nil {
			t.Fatalf("status %d must fail", status)
		}
		if calls, _ := seen(); calls != 1 {
			t.Fatalf("status %d: %d calls, a refusal is final", status, calls)
		}
	}
}

func TestResendGivesUpAfterThreeAttempts(t *testing.T) {
	s, seen := resendAt(t, http.StatusInternalServerError)
	if err := s.Send(context.Background(), "a@example.test", "Hi", "<p>x</p>"); err == nil {
		t.Fatal("a provider that keeps failing must surface the error")
	}
	if calls, _ := seen(); calls != 3 {
		t.Fatalf("%d calls, want 3", calls)
	}
}
