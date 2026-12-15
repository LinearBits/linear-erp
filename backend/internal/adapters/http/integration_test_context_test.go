package http

import (
	"context"
	"net/http"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// withIntegrationTestAuth injects JWT claims and tenant scope so integration RBAC middleware passes in tests.
func withIntegrationTestAuth(ctx context.Context, role string) context.Context {
	claims := &platformauth.Claims{
		UserID:   "test-user-1",
		TenantID: "test-tenant-1",
		Role:     role,
	}
	ctx = platformhttp.WithClaimsForTest(ctx, claims)
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: "test-tenant-1",
		UserID:   "test-user-1",
		Role:     role,
	})
	return ctx
}

func withIntegrationTestAuthRequest(r *http.Request, role string) *http.Request {
	return r.WithContext(withIntegrationTestAuth(r.Context(), role))
}
