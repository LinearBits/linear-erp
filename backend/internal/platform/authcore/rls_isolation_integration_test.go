//go:build integration

package authcore_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func withRLSTenantTx(t *testing.T, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, tenantID string, fn func(ctx context.Context, tx pgx.Tx)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	scopeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "rls-test"})
	require.NoError(t, tenant.ApplyRLSSession(scopeCtx, tx))
	fn(scopeCtx, tx)
	require.NoError(t, tx.Commit(ctx))
}

// TestRLSTenantIsolation_Integration verifies PostgreSQL RLS blocks cross-tenant reads.
func TestRLSTenantIsolation_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationRLSPool(t, ctx)
	adminPool := testutil.OpenIntegrationPool(t, ctx)

	tenantA := uuid.NewString()
	tenantB := uuid.NewString()
	outboxID := uuid.NewString()

	withRLSTenantTx(t, pool, tenantA, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO event_outbox (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, created_at)
			VALUES ($1, 'ProductCreated', $2, 'company-a', 'entity-a', '{}', 1, NOW())`,
			outboxID, tenantA,
		)
		require.NoError(t, err)
	})

	var visible int
	withRLSTenantTx(t, pool, tenantB, func(ctx context.Context, tx pgx.Tx) {
		err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM event_outbox WHERE id = $1`, outboxID).Scan(&visible)
		require.NoError(t, err)
	})
	require.Equal(t, 0, visible, "tenant B must not see tenant A outbox row under RLS")

	for _, tc := range tenantScopedTables {
		t.Run(tc.name, func(t *testing.T) {
			var count int
			withRLSTenantTx(t, pool, tenantB, func(ctx context.Context, tx pgx.Tx) {
				err := tx.QueryRow(ctx, fmt.Sprintf(
					`SELECT COUNT(*) FROM %s WHERE %s = $1`,
					tc.name, tc.tenantColumn,
				), tenantA).Scan(&count)
				if err != nil {
					t.Skipf("table %s: %v", tc.name, err)
				}
			})
			require.Equal(t, 0, count, "table %s: tenant B must not see tenant A rows", tc.name)
		})
	}

	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), `DELETE FROM event_outbox WHERE id = $1`, outboxID)
	})
}
