package http

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type hijackingRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (r *hijackingRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	r.hijacked = true
	return nil, nil, nil
}

type unwrapOnlyWriter struct{ http.ResponseWriter }

func (w unwrapOnlyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func TestUpgradeWriterReachesTheHijackerBehindUnwrapOnlyWrappers(t *testing.T) {
	inner := &hijackingRecorder{ResponseRecorder: httptest.NewRecorder()}
	w := UpgradeWriter(unwrapOnlyWriter{inner})
	hj, ok := w.(http.Hijacker)
	if !ok {
		t.Fatal("UpgradeWriter must return an http.Hijacker")
	}
	if _, _, err := hj.Hijack(); err != nil || !inner.hijacked {
		t.Fatalf("hijack through Unwrap: err=%v hijacked=%v", err, inner.hijacked)
	}
	if got := UpgradeWriter(inner); got != http.ResponseWriter(inner) {
		t.Fatal("a writer that already hijacks must be returned as is")
	}
}
