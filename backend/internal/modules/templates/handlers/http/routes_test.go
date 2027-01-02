package templateshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestProtectedRouteRequiresAuth(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/templates", func(r chi.Router) {
		NewRoutes(nil, authztest.RealAuthorizationPort()).Mount(r)
	})
	req := httptest.NewRequest(http.MethodPost, "/templates/validate", strings.NewReader(`{"content":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

type viewTemplatesAuthz struct{ authztest.DenyAll }

func (viewTemplatesAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "template" && action == plugincaps.ActionView {
		return nil
	}
	return authztest.DenyAll{}.CheckPermission(context.Background(), resource, action)
}

func TestPartialsRouteRequiresCompanyScope(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/templates", func(r chi.Router) {
		NewRoutes(nil, viewTemplatesAuthz{}).Mount(r)
	})
	req := httptest.NewRequest(http.MethodGet, "/templates/partials", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{UserID: "u1", Role: "platform_admin"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET /templates/partials without company scope returned %d, want 403", rec.Code)
	}
}
