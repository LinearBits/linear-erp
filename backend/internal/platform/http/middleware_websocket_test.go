package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A WebSocket handshake skips compression, and must still reach the next
// handler exactly once: the bypass once re-entered the outermost chain and
// recursed until the stack overflowed.
func TestCommonMiddleware_WebSocketUpgradeReachesNextOnce(t *testing.T) {
	calls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusSwitchingProtocols)
	})
	handler := CommonMiddleware(MiddlewareConfig{CORSOrigins: []string{"https://erp.example.com"}})(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeHTTP(rec, req)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("WebSocket upgrade did not return: the compress bypass recursed")
	}
	if calls != 1 {
		t.Fatalf("next handler ran %d times, want 1", calls)
	}
}
