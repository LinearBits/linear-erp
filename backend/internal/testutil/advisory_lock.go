package testutil

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// RunWhileLocked starts each fn in turn while another session holds the
// advisory lock on hashtextextended(key, 0), and lets the lock go once all of
// them wait for it. Postgres then grants it in that order, so the transaction
// of every fn after the first has a snapshot older than the writes of those
// before it. It returns their errors in order.
func RunWhileLocked(ctx context.Context, tb testing.TB, pool *pgxpool.Pool, key string, fns ...func() error) []error {
	tb.Helper()
	tx, err := pool.Begin(ctx)
	require.NoError(tb, err, "begin lock holder")
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key)
	require.NoError(tb, err, "hold advisory lock")

	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Go(func() { errs[i] = fn() })
		require.Eventually(tb, func() bool {
			var waiting int
			err := tx.QueryRow(ctx, `
				SELECT count(*) FROM pg_locks w
				JOIN pg_locks h USING (locktype, database, classid, objid, objsubid)
				WHERE w.locktype = 'advisory' AND NOT w.granted AND h.granted AND h.pid = pg_backend_pid()`).Scan(&waiting)
			return err == nil && waiting == i+1
		}, 15*time.Second, 5*time.Millisecond, "writer %d should wait for the lock on %q", i, key)
	}
	require.NoError(tb, tx.Rollback(ctx), "release advisory lock")
	wg.Wait()
	return errs
}
