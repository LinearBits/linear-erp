package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestTraceparentContextMiddleware_Disabled(t *testing.T) {
	mw := TraceparentContextMiddleware(false)
	var got string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = logging.TraceIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
	rec := httptest.NewRecorder()
	mw(next).ServeHTTP(rec, req)
	if got != "" {
		t.Fatalf("expected no trace id when disabled, got %q", got)
	}
}

func TestTraceparentContextMiddleware_SetsTraceIDAndTracestate(t *testing.T) {
	mw := TraceparentContextMiddleware(true)
	var tid, ts string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid = logging.TraceIDFromContext(r.Context())
		ts = logging.TraceStateFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
	req.Header.Set("tracestate", "vendor1=value1,vendor2=value2")
	rec := httptest.NewRecorder()
	mw(next).ServeHTTP(rec, req)
	if tid != "0af7651916cd43dd8448eb211c80319c" {
		t.Fatalf("trace id: got %q", tid)
	}
	if ts != "vendor1=value1,vendor2=value2" {
		t.Fatalf("tracestate: got %q", ts)
	}
}

func TestTraceparentContextMiddleware_InvalidTraceparent(t *testing.T) {
	mw := TraceparentContextMiddleware(true)
	var tid string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid = logging.TraceIDFromContext(r.Context())
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("traceparent", "not-valid")
	mw(next).ServeHTTP(httptest.NewRecorder(), req)
	if tid != "" {
		t.Fatalf("expected empty trace id, got %q", tid)
	}
}

func TestTraceparentContextMiddleware_PreservesExistingTraceID(t *testing.T) {
	mw := TraceparentContextMiddleware(true)
	existing := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := logging.TraceIDFromContext(r.Context()); got != existing {
			t.Fatalf("trace id: want %q, got %q", existing, got)
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logging.WithTraceID(req.Context(), existing))
	req.Header.Set("traceparent", "00-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb-b7ad6b7169203331-01")
	mw(next).ServeHTTP(httptest.NewRecorder(), req)
}

func TestTraceparentContextMiddleware_TracestateOnly(t *testing.T) {
	mw := TraceparentContextMiddleware(true)
	var tid, ts string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid = logging.TraceIDFromContext(r.Context())
		ts = logging.TraceStateFromContext(r.Context())
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("tracestate", "a=b")
	mw(next).ServeHTTP(httptest.NewRecorder(), req)
	if tid != "" {
		t.Fatalf("expected no trace id without valid traceparent, got %q", tid)
	}
	if ts != "a=b" {
		t.Fatalf("tracestate: got %q", ts)
	}
}
