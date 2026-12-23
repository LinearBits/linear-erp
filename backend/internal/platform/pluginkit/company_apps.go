package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CompanyHasApps reports whether a company has every one of the apps on. Work
// that goes through many companies asks here: its context names none of them,
// and without a company only the workspace's own switch would count. A nil
// enabled has every app on.
func CompanyHasApps(ctx context.Context, enabled func(ctx context.Context, tenantID, pluginID string) bool, tenantID, companyID string, pluginIDs ...string) bool {
	if enabled == nil {
		return true
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	for _, id := range pluginIDs {
		if !enabled(ctx, tenantID, id) {
			return false
		}
	}
	return true
}
