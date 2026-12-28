package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPSRedirectMiddleware_RedirectsForwardedHTTP(t *testing.T) {
	mw := HTTPSRedirectMiddleware()
	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "http://api.example.com/v1/products", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-Proto", "http")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if called {
		t.Fatal("handler should not run on redirect")
	}
	if rr.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusMovedPermanently)
	}
	if loc := rr.Header().Get("Location"); loc != "https://api.example.com/v1/products" {
		t.Fatalf("location = %q", loc)
	}
}

func TestHTTPSRedirectMiddleware_AllowsForwardedHTTPS(t *testing.T) {
	mw := HTTPSRedirectMiddleware()
	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "http://api.example.com/v1/products", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if !called {
		t.Fatal("expected handler to run for forwarded https")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestHTTPSRedirectMiddleware_RejectsUnsafeMethodsInsteadOfRedirecting(t *testing.T) {
	mw := HTTPSRedirectMiddleware()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			called := false
			handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))

			req := httptest.NewRequest(method, "http://api.example.com/v1/functions/checkTenantHostAvailability", nil)
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("X-Forwarded-Proto", "http")
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if called {
				t.Fatal("handler should not run without https")
			}
			if rr.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rr.Code, http.StatusForbidden)
			}
			// A 301 here would drop the request body and turn the call into a GET.
			if loc := rr.Header().Get("Location"); loc != "" {
				t.Fatalf("location = %q, want no redirect", loc)
			}
		})
	}
}

func TestHTTPSRedirectMiddleware_AllowsMissingForwardedProto(t *testing.T) {
	// Edge routes that do not set X-Forwarded-Proto at all (/healthz, /readyz,
	// /metrics) must pass through rather than redirect.
	mw := HTTPSRedirectMiddleware()
	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "http://api.example.com/healthz", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if !called {
		t.Fatal("expected handler to run when X-Forwarded-Proto is absent")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestHTTPSRedirectMiddleware_IgnoresUntrustedForwardedHTTP(t *testing.T) {
	mw := HTTPSRedirectMiddleware()
	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "http://api.example.com/v1/products", nil)
	req.RemoteAddr = "198.51.100.5:1234"
	req.Header.Set("X-Forwarded-Proto", "http")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if !called || rr.Code != http.StatusOK {
		t.Fatalf("untrusted X-Forwarded-Proto triggered redirect: called=%v status=%d", called, rr.Code)
	}
}
