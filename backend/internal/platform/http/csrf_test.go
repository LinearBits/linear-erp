package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginCheckMiddleware_BearerSkipsOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mw := OriginCheckMiddleware([]string{"https://app.example.com"})(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)
	req.Header.Set("Authorization", "Bearer test-token")

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("expected Bearer request without Origin to pass; got %d", rec.Code)
	}
}

func TestOriginCheckMiddleware_LoopbackOriginEquivalent(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mw := OriginCheckMiddleware([]string{"http://localhost:5173"})(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/handoff", http.NoBody)
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Origin", "http://127.0.0.1:5173")

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("expected loopback origin equivalent to pass; got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestOriginCheckMiddleware_ExemptSkipsOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	exempt := func(r *http.Request) bool { return r.URL.Path == "/api/v1/public/hooks/signed" }
	mw := OriginCheckMiddleware([]string{"https://app.example.com"}, exempt)(next)

	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/v1/public/hooks/signed", http.StatusTeapot},
		{"/api/v1/public/other", http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, http.NoBody)
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("POST %s without Origin: got %d want %d body=%s", tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestOriginCheckMiddleware_NoBearerRequiresOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mw := OriginCheckMiddleware([]string{"https://app.example.com"})(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected POST without Bearer and without Origin to be forbidden; got %d body=%s",
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestOriginCheckMiddleware_SameHostRequiresMatchingScheme(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mw := OriginCheckMiddleware([]string{"https://app.example.com"})(next)

	req := httptest.NewRequest(http.MethodPost, "https://erp.example.com/api/v1/x", http.NoBody)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "http://erp.example.com")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected scheme-mismatched same-host origin to be forbidden; got %d", rec.Code)
	}

	reqHTTPS := httptest.NewRequest(http.MethodPost, "https://erp.example.com/api/v1/x", http.NoBody)
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	reqHTTPS.Header.Set("Origin", "https://erp.example.com")
	recHTTPS := httptest.NewRecorder()
	mw.ServeHTTP(recHTTPS, reqHTTPS)
	if recHTTPS.Code != http.StatusTeapot {
		t.Fatalf("expected matching-scheme same-host origin to pass; got %d", recHTTPS.Code)
	}
}
