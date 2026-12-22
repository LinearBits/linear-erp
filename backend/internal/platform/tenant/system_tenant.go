package tenant

import (
	"context"
	"strings"
)

// SystemTenantID is the platform's own tenant, kernel.system_tenant_id() in
// the schema. Platform-scoped rows (catalogs, platform audit events) live in
// it; no customer works in it.
const SystemTenantID = "00000000-0000-4000-8000-000000000001"

// IsSystemTenant reports whether tenantID is the platform's own tenant.
func IsSystemTenant(tenantID string) bool {
	return strings.EqualFold(strings.TrimSpace(tenantID), SystemTenantID)
}

// OrSystem returns ctx, or ctx scoped to the platform's own tenant when it has
// none. An operator action that concerns the server and no workspace is audited
// there: an audit row needs a tenant.
func OrSystem(ctx context.Context) context.Context {
	scope := FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) != "" {
		return ctx
	}
	scope.TenantID = SystemTenantID
	return WithScope(ctx, scope)
}
