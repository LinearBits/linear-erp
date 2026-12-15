package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInternalOpsMiddleware_loopbackAllowed(t *testing.T) {
	t.Parallel()
	h := InternalOpsMiddleware("")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "127.0.0.1:9"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestInternalOpsMiddleware_loopbackWithForwardedHeaderDenied(t *testing.T) {
	t.Parallel()
	h := InternalOpsMiddleware("s3cret")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("must not serve proxied loopback request without bearer token")
	}))
	for _, hdr := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "CF-Connecting-IP"} {
		req := httptest.NewRequest(http.MethodGet, "/workerz", nil)
		req.RemoteAddr = "127.0.0.1:42000"
		req.Header.Set(hdr, "203.0.113.9")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("header %s: status=%d, want 404", hdr, rec.Code)
		}
	}
}

func TestInternalOpsMiddleware_remoteWithoutToken404(t *testing.T) {
	t.Parallel()
	h := InternalOpsMiddleware("")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("must not serve")
	}))
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "203.0.113.9:443"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestInternalOpsMiddleware_bearerAllowsRemote(t *testing.T) {
	t.Parallel()
	h := InternalOpsMiddleware("s3cret")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "203.0.113.9:443"
	req.Header.Set("Authorization", "Bearer s3cret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
}
