//go:build integration

package erp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A shop that was just created lists the apps that are on, stored switch or
// not, and its staff have leave types to ask for.
func TestNewShopStartsReady(t *testing.T) {
	ctx := t.Context()
	rt, pool := openIntegrationRuntime(ctx, t)
	email := uniqueEmail("small-shop")
	shop, err := provision(ctx, rt, email, "Corner Shop")
	require.NoError(t, err)

	enabled := func() []string {
		workspaces, err := rt.ListWorkspacesForEmail(ctx, email)
		require.NoError(t, err)
		require.Len(t, workspaces, 1)
		return workspaces[0].EnabledModules
	}
	require.Subset(t, enabled(), []string{"pos", "sales", "inventory", "catalog", "customers", "purchasing"})
	require.NotContains(t, enabled(), "loyalty")

	_, err = pool.Exec(ctx, `
		INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, created_at, updated_at, raw_payload)
		SELECT gen_random_uuid()::text, $1, NULL, m.id, m.code, true, 'active', now(), now(), '{}' FROM modules m WHERE m.code = 'loyalty' AND m.deleted_at IS NULL`, shop.TenantID)
	require.NoError(t, err)
	require.Contains(t, enabled(), "loyalty")

	require.Eventually(t, func() bool {
		var n int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM leave_types WHERE tenant_id = $1 AND deleted_at IS NULL`, shop.TenantID).Scan(&n)
		return err == nil && n == 2
	}, 20*time.Second, 200*time.Millisecond, "leave types of a new shop")
}
