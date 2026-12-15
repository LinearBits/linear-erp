//go:build integration

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func openIntegrationPool(t *testing.T) db.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return testutil.OpenIntegrationRLSDBPool(t, ctx)
}

// TestRLSPoolAutocommitList_Integration verifies tenant isolation on non-transactional List.
func TestRLSPoolAutocommitList_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	pool := openIntegrationPool(t)
	adminCtx, adminCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer adminCancel()
	adminPool := testutil.OpenIntegrationPool(t, adminCtx)
	tenantA := uuid.NewString()
	tenantB := uuid.NewString()
	outboxID := uuid.NewString()

	ctxA, cancelA := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelA()
	ctxA = tenant.WithScope(ctxA, tenant.Scope{TenantID: tenantA, CompanyID: "company-a", UserID: "rls-test"})
	_, err := pool.Exec(ctxA, `
		INSERT INTO event_outbox (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, created_at)
		VALUES ($1, 'ProductCreated', $2, 'company-a', 'entity-a', '{}', 1, NOW())`,
		outboxID, tenantA,
	)
	require.NoError(t, err)

	ctxB, cancelB := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelB()
	ctxB = tenant.WithScope(ctxB, tenant.Scope{TenantID: tenantB, CompanyID: "company-b", UserID: "rls-test"})
	var count int
	err = pool.QueryRow(ctxB, `SELECT COUNT(*) FROM event_outbox WHERE id = $1`, outboxID).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 0, count)

	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), `DELETE FROM event_outbox WHERE id = $1`, outboxID)
	})
}
