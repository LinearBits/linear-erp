//go:build integration

package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/tickets/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSyncReplyOnCommentUpdateAndLifecycleInPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)

	ticketID := uuid.NewString()
	comment1 := uuid.NewString()
	comment2 := uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ticket_comments WHERE ticket_id = $1`, ticketID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tickets WHERE id = $1`, ticketID)
	})

	_, err := pool.Exec(ctx, `INSERT INTO tickets (id, tenant_id, company_id, ticket_number, subject, status, ticket_origin)
		VALUES ($1, $2, $3, $4, 'Reply sync check', 'open', 'erp')`,
		ticketID, tenantID, companyID, "TK-"+ticketID[:8])
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO ticket_comments (id, tenant_id, company_id, ticket_id, body, internal, status, author_role)
		VALUES
		($1, $2, $3, $4, 'First reply', false, 'active', 'operator'),
		($5, $2, $3, $4, 'Second reply', false, 'active', 'operator')`,
		comment1, tenantID, companyID, ticketID, comment2)
	require.NoError(t, err)

	svc := service.New(depstest.Complete(pluginkit.ServiceDeps{DB: pool, Registry: pluginkit.NewServiceRegistry()}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})

	// Flip comment2 to internal=true and invoke SyncReplyOnCommentUpdate.
	_, err = pool.Exec(ctx, `UPDATE ticket_comments SET internal = true WHERE id = $1`, comment2)
	require.NoError(t, err)
	require.NoError(t, svc.SyncReplyOnCommentUpdate(scoped, comment2, map[string]any{"ticket_id": ticketID, "internal": true}))

	var replyCount int
	var lastRole string
	var hasFirst, hasLast bool
	readStats := func() {
		t.Helper()
		err := pool.QueryRow(ctx, `SELECT reply_count, last_reply_role, first_response_at IS NOT NULL, last_reply_at IS NOT NULL
			FROM tickets WHERE id = $1`, ticketID).Scan(&replyCount, &lastRole, &hasFirst, &hasLast)
		require.NoError(t, err)
	}
	readStats()
	require.Equal(t, 1, replyCount)
	require.Equal(t, "operator", lastRole)
	require.True(t, hasFirst)
	require.True(t, hasLast)

	// Archive comment1 via lifecycle sync -> zero remaining public replies.
	_, err = pool.Exec(ctx, `UPDATE ticket_comments SET archived = true, status = 'archived' WHERE id = $1`, comment1)
	require.NoError(t, err)
	require.NoError(t, svc.SyncReplyOnCommentLifecycle(scoped, comment1, "archive", map[string]any{"ticket_id": ticketID}))

	readStats()
	require.Equal(t, 0, replyCount)
	require.Equal(t, "", lastRole)
	require.False(t, hasFirst)
	require.False(t, hasLast)
}
