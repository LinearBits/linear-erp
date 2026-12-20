//go:build integration

package db_test

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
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

// countingConn counts the flushes pgx makes: one per round trip.
type countingConn struct {
	net.Conn
	writes *atomic.Int64
}

func (c countingConn) Write(b []byte) (int, error) {
	c.writes.Add(1)
	return c.Conn.Write(b)
}

// openSingleConnRLSPool returns an RLS pool over one connection, so every query
// reuses it, the raw pool to inspect that connection, and its round trips.
func openSingleConnRLSPool(t *testing.T) (*db.RLSPool, *pgxpool.Pool, *atomic.Int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := testutil.OpenIntegrationRLSPool(t, ctx).Config()
	writes := &atomic.Int64{}
	cfg.MaxConns = 1
	dial := cfg.ConnConfig.DialFunc
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		return countingConn{Conn: conn, writes: writes}, err
	}
	raw, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(raw.Close)
	return db.NewRLSPool(raw), raw, writes
}

func TestRLSPoolAutocommitIsOneRoundTripAndLeavesNoTenant_Integration(t *testing.T) {
	pool, raw, writes := openSingleConnRLSPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tenantID := uuid.NewString()
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: "company-a", UserID: "rls-test"})

	const current = `SELECT COALESCE(current_setting('app.tenant_id', true), '') || $1::text`
	requireNoTenant := func() {
		t.Helper()
		var left string
		require.NoError(t, raw.QueryRow(ctx, current, "").Scan(&left))
		require.Empty(t, left, "the pooled connection kept a tenant")
	}
	queryRow := func() {
		var got string
		require.NoError(t, pool.QueryRow(scoped, current, "").Scan(&got))
		require.Equal(t, tenantID, got)
	}
	query := func() {
		rows, err := pool.Query(scoped, current, "")
		require.NoError(t, err)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		require.Equal(t, []string{tenantID}, got)
	}
	exec := func() {
		tag, err := pool.Exec(scoped, current, "")
		require.NoError(t, err)
		require.EqualValues(t, 1, tag.RowsAffected())
	}
	for name, run := range map[string]func(){"query row": queryRow, "query": query, "exec": exec} {
		run()
		requireNoTenant()
		before := writes.Load()
		run()
		require.EqualValues(t, 1, writes.Load()-before, name)
	}

	// A caller that stops early, a script without arguments and a scope with no
	// tenant leave the connection clean too.
	rows, err := pool.Query(scoped, `SELECT generate_series(1, $1::int)`, 5000)
	require.NoError(t, err)
	require.True(t, rows.Next())
	rows.Close()
	require.NoError(t, rows.Err())
	requireNoTenant()
	_, err = pool.Exec(scoped, `SELECT 1; SELECT 2`)
	require.NoError(t, err)
	requireNoTenant()
	var unscoped string
	require.NoError(t, pool.QueryRow(ctx, current, "").Scan(&unscoped))
	require.Empty(t, unscoped)
}

func TestRLSPoolAutocommitReportsEveryFailure_Integration(t *testing.T) {
	pool, raw, _ := openSingleConnRLSPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: "company-a", UserID: "rls-test"})

	conn, err := raw.Acquire(ctx)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `CREATE TEMP TABLE rls_deferred (id int UNIQUE DEFERRABLE INITIALLY DEFERRED); INSERT INTO rls_deferred VALUES (1)`)
	require.NoError(t, err)
	conn.Release()

	for name, tc := range map[string]struct {
		sql  string
		args []any
		code string
	}{
		"rejected when prepared": {`SELECT $1::int FROM no_such_table_here`, []any{1}, "42P01"},
		"failed while running":   {`SELECT 1 / $1::int`, []any{0}, "22012"},
		"failed at commit":       {`INSERT INTO rls_deferred VALUES ($1) RETURNING id`, []any{1}, "23505"},
	} {
		requireCode := func(err error) {
			t.Helper()
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr, name)
			require.Equal(t, tc.code, pgErr.Code, name)
		}
		_, err := pool.Exec(scoped, tc.sql, tc.args...)
		requireCode(err)
		var id int
		requireCode(pool.QueryRow(scoped, tc.sql, tc.args...).Scan(&id))
		rows, err := pool.Query(scoped, tc.sql, tc.args...)
		if err == nil {
			_, err = pgx.CollectRows(rows, pgx.RowTo[int])
		}
		requireCode(err)
	}
	var kept int
	require.NoError(t, pool.QueryRow(scoped, `SELECT count(*) FROM rls_deferred WHERE id = $1`, 1).Scan(&kept))
	require.Equal(t, 1, kept)
}
