package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The plan functions answer 403 under a tenant scope, so an operator can only
// reach them if the tenant gate lets a tenant-less request through.
func TestPlatformPlanFunctionsRunWithoutTenant(t *testing.T) {
	for _, path := range []string{
		"/api/v1/functions/platformListPlans",
		"/api/v1/functions/platformSavePlan",
		"/api/v1/functions/platformsaveplan",
	} {
		for role, want := range map[string]int{
			"platform_admin": http.StatusNoContent,
			"tenant_admin":   http.StatusUnauthorized,
		} {
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{Role: role, UserID: "operator-1"}))
			response := httptest.NewRecorder()
			RequireTenantContext(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(response, req)
			if response.Code != want {
				t.Errorf("%s as %s: got %d, want %d: %s", path, role, response.Code, want, response.Body.String())
			}
		}
	}
}

func TestPlatformAuditRouteWithoutTenant(t *testing.T) {
	for _, test := range []struct {
		role string
		want int
	}{
		{"platform_admin", http.StatusNoContent},
		{"tenant_admin", http.StatusUnauthorized},
		{"setup_admin", http.StatusUnauthorized},
	} {
		t.Run(test.role, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/getPlatformAuditLogs", nil)
			req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{Role: test.role, UserID: "operator-1"}))
			response := httptest.NewRecorder()
			RequireTenantContext(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(response, req)
			if response.Code != test.want {
				t.Fatalf("got %d, want %d: %s", response.Code, test.want, response.Body.String())
			}
		})
	}
}
