package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// Tenant banner routes must not pass through RequirePlatformSuperUser on the
// narrow /api/v1/platform/logging|dlq admin groups.
func TestPlatformStatusBannerRoutes_NotBlockedByPlatformAdminMiddleware(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(
		"b8a0a4ec-25b9-5351-b0db-f01f3f8fd899",
		"3fe04af4-c111-55e1-950d-90b8d9fd3534",
		"test.companyadmin@linearbits.com",
		"company_admin",
	))
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(platformhttp.AuthMiddleware(jwtMgr))
		r.Use(platformhttp.TenantScopeMiddleware(nil))
		r.Get("/platform/maintenance/active", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	mountPlatformAdminRoutes(r, platformcfgDefaults(), nil, platformhttp.AuthMiddleware(jwtMgr), nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/maintenance/active", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code == http.StatusForbidden {
		t.Fatalf("tenant banner route blocked: %s", rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func platformcfgDefaults() platformcfg.Config {
	return platformcfg.Config{}
}

func TestPlatformAdminLogging_StillRequiresSuperUser(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(
		"b8a0a4ec-25b9-5351-b0db-f01f3f8fd899",
		"3fe04af4-c111-55e1-950d-90b8d9fd3534",
		"test.companyadmin@linearbits.com",
		"company_admin",
	))
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := chi.NewRouter()
	mountPlatformAdminRoutes(r, platformcfgDefaults(), nil, platformhttp.AuthMiddleware(jwtMgr), nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/logging/level", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tenant on admin logging route, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestWebhookDLQRoutes_Return503WhenDLQUnwired(t *testing.T) {
	r := chi.NewRouter()
	mountDeadLetterRoutes(r, nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
}
