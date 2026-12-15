package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDevSPARedirectMiddleware(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})

	handler := DevSPARedirectMiddleware(true, "5174")(next)

	t.Run("redirects platform SPA path to frontend dev port", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://admin.localhost:8081/platform/Login?x=1", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusTemporaryRedirect {
			t.Fatalf("status=%d want %d", rec.Code, http.StatusTemporaryRedirect)
		}
		if got := rec.Header().Get("Location"); got != "http://admin.localhost:5174/platform/Login?x=1" {
			t.Fatalf("Location=%q", got)
		}
	})

	t.Run("empty port defaults to 5174", func(t *testing.T) {
		t.Parallel()
		def := DevSPARedirectMiddleware(true, "")(next)
		req := httptest.NewRequest(http.MethodGet, "http://admin.localhost:8081/platform/", nil)
		rec := httptest.NewRecorder()
		def.ServeHTTP(rec, req)
		if got := rec.Header().Get("Location"); got != "http://admin.localhost:5174/platform/" {
			t.Fatalf("Location=%q", got)
		}
	})

	t.Run("passes through API paths", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8081/api/v1/public/settings", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d want passthrough 404", rec.Code)
		}
	})

	t.Run("disabled passes through", func(t *testing.T) {
		t.Parallel()
		off := DevSPARedirectMiddleware(false, "5174")(next)
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8081/platform/", nil)
		rec := httptest.NewRecorder()
		off.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d want passthrough", rec.Code)
		}
	})
}
