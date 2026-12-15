package tenant

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// AdminRequiresExplicitTenant reports whether platform/setup admins must declare
// tenant scope (via JWT or X-Tenant-ID) before tenant-scoped entity access.
func AdminRequiresExplicitTenant(scope Scope) bool {
	return scope.IsSuperAdmin() || scope.IsSetupAdmin() || scope.IsPlatformSuperUser()
}

// RequireAdminTenantScope returns an error when an admin accesses tenant-scoped
// entities without an explicit tenant in scope. Break-glass allows read paths only
// (callers pass write=false for list/get).
func RequireAdminTenantScope(ctx context.Context, entityKey string, write bool) error {
	scope := FromContext(ctx)
	if !AdminRequiresExplicitTenant(scope) {
		return nil
	}
	behavior := entitypolicy.GetBehavior(entityKey)
	if !behavior.TenantScoped {
		return nil
	}
	if strings.TrimSpace(scope.TenantID) != "" {
		return nil
	}
	// Break-glass is a platform-operator incident tool. A self-signup
	// setup_admin is not a platform operator (it is pre-onboarding and keeps a
	// DB RLS bypass only to read its own bootstrap rows), so it must never use
	// break-glass to clear the tenant-scope gate — that would be the only barrier
	// left in front of the Global-read short-circuit in validateReadScope.
	if breakglass.Active(ctx) && !write && !scope.IsSetupAdmin() {
		attrs := []slog.Attr{
			slog.String("actor_user_id", scope.UserID),
			slog.String("actor_role", scope.Role),
			slog.String("tenant_id", scope.TenantID),
			slog.String("company_id", scope.CompanyID),
		}
		if reason := breakglass.Reason(ctx); reason != "" {
			attrs = append(attrs, slog.String("reason", reason))
		}
		breakglass.Log(ctx, "admin.unscoped_read", attrs...)
		return nil
	}
	if breakglass.Active(ctx) && write {
		return MissingTenantScopeError(entityKey)
	}
	return MissingTenantScopeError(entityKey)
}
