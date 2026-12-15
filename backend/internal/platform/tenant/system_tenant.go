package tenant

import "strings"

// SystemTenantID is the platform's own tenant, kernel.system_tenant_id() in
// the schema. Platform-scoped rows (catalogs, platform audit events) live in
// it; no customer works in it.
const SystemTenantID = "00000000-0000-4000-8000-000000000001"

// IsSystemTenant reports whether tenantID is the platform's own tenant.
func IsSystemTenant(tenantID string) bool {
	return strings.EqualFold(strings.TrimSpace(tenantID), SystemTenantID)
}
