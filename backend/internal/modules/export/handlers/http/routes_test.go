package exporthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestProtectedRouteRequiresAuth(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/export", func(r chi.Router) {
		NewRoutes(nil, authztest.RealAuthorizationPort()).Mount(r)
	})
	req := httptest.NewRequest(http.MethodPost, "/export/", strings.NewReader(`{"entity_name":"customer","format":"csv"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("expected 401/403 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}
