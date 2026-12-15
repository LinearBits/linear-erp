package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// TestRouteAuthMiddlewareReturns401WithoutBearer verifies AuthMiddleware rejects
// requests with no Authorization header (short-mode safe; no DB).
func TestRouteAuthMiddlewareReturns401WithoutBearer(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	authMW := platformhttp.AuthMiddleware(jwtMgr)

	r := chi.NewRouter()
	r.With(authMW).Get("/api/v1/entities/products", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/products", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer token, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestRouteAuthMiddlewareReturns401ForMalformedBearer verifies invalid token format.
func TestRouteAuthMiddlewareReturns401ForMalformedBearer(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	authMW := platformhttp.AuthMiddleware(jwtMgr)

	r := chi.NewRouter()
	r.With(authMW).Post("/api/v1/functions/getUsers", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/getUsers", nil)
	req.Header.Set("Authorization", "NotBearer token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for malformed Authorization header, got %d: %s", rec.Code, rec.Body.String())
	}
}
