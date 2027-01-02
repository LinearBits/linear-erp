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
	require.Contains(t, enabled(), "loyalty")
	setTenantAppEnabled(ctx, t, pool, shop.TenantID, "loyalty", false)
	require.NotContains(t, enabled(), "loyalty")
	setTenantAppEnabled(ctx, t, pool, shop.TenantID, "loyalty", true)
	require.Contains(t, enabled(), "loyalty")

	// The shared outbox drains oldest first. Prior runs can leave thousands
	// of unrelated events ahead of this company's provisioning event.
	_, err = pool.Exec(ctx, `
		UPDATE event_outbox SET created_at = TIMESTAMPTZ 'epoch'
		WHERE tenant_id = $1 AND company_id = $2 AND event_type = 'company.provisioned' AND delivered_at IS NULL`, shop.TenantID, shop.CompanyID)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		var n int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM leave_types WHERE tenant_id = $1 AND deleted_at IS NULL`, shop.TenantID).Scan(&n)
		return err == nil && n == 2
	}, 20*time.Second, 200*time.Millisecond, "leave types of a new shop")
}
