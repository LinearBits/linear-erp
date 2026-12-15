package app

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// wireSetupAdminTenantGuard lets a tenant-less setup_admin act only inside the
// workspace it created itself (tenants.created_by_id), never in another tenant
// however empty: an operator-provisioned tenant has no members either.
func wireSetupAdminTenantGuard(pool db.Pool) {
	if pool == nil {
		return
	}
	platformhttp.SetSetupAdminTenantClaimCheck(setupAdminCreatedTenant(pool))
}

func setupAdminCreatedTenant(pool db.Pool) platformhttp.SetupAdminTenantClaimCheck {
	return func(ctx context.Context, tenantID, userID string) (bool, error) {
		var own bool
		err := pool.QueryRow(tenant.BypassContext(ctx), `
			SELECT EXISTS (
				SELECT 1 FROM tenants
				WHERE id = $1::uuid AND created_by_id = $2 AND deleted_at IS NULL
			)`, tenantID, userID).Scan(&own)
		return own, err
	}
}
