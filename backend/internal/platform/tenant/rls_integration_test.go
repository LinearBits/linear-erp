//go:build integration

package tenant_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func openRLSPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return testutil.OpenIntegrationRLSPool(t, ctx)
}

func openAdminPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return testutil.OpenIntegrationPool(t, ctx)
}

func withTenantRLS(t *testing.T, pool *pgxpool.Pool, tenantID, companyID string, fn func(ctx context.Context, tx pgx.Tx)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	scopeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "rls-test"})
	require.NoError(t, tenant.ApplyRLSSession(scopeCtx, tx))
	fn(scopeCtx, tx)
}

// TestCrossTenantBlocked_Integration verifies PostgreSQL RLS blocks reads across tenants.
func TestCrossTenantBlocked_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	pool := openRLSPool(t)
	adminPool := openAdminPool(t)

	tenantA := uuid.NewString()
	tenantB := uuid.NewString()
	outboxID := uuid.NewString()

	withTenantRLS(t, pool, tenantA, "company-a", func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO event_outbox (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, created_at)
			VALUES ($1, 'ProductCreated', $2, 'company-a', 'entity-a', '{}', 1, NOW())`,
			outboxID, tenantA,
		)
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
	})

	var visibleToB int
	withTenantRLS(t, pool, tenantB, "company-b", func(ctx context.Context, tx pgx.Tx) {
		err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM event_outbox WHERE id = $1`, outboxID).Scan(&visibleToB)
		require.NoError(t, err)
	})

	require.Equal(t, 0, visibleToB, "tenant B must not see tenant A outbox row under RLS")

	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), `DELETE FROM event_outbox WHERE id = $1`, outboxID)
	})
}
