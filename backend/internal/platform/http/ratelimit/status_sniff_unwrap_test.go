package ratelimit

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type hijackRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (r *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	r.hijacked = true
	return nil, nil, nil
}

func TestStatusSniffWriterLetsWebSocketsHijack(t *testing.T) {
	inner := &hijackRecorder{ResponseRecorder: httptest.NewRecorder()}
	sniff := &statusSniffResponseWriter{ResponseWriter: inner, code: http.StatusOK}
	if _, _, err := http.NewResponseController(sniff).Hijack(); err != nil || !inner.hijacked {
		t.Fatalf("hijack through the rate limiter's writer: err=%v hijacked=%v", err, inner.hijacked)
	}
}
