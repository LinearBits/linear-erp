//go:build integration

package coderevision

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An approval and an applied save of one resource race: the second waits on
// the first one's open transaction and must then account for what it
// published. Production pools run at REPEATABLE READ, where the waiter's
// snapshot predates the first commit.
func TestConcurrentPublishesLeaveOneLiveRevisionOnPostgres(t *testing.T) {
	cases := []struct {
		name      string
		priorLive bool
		saveFirst bool
		wantLive  int
	}{
		{name: "approval then save over a live revision", priorLive: true, wantLive: 3},
		{name: "approval then save of a first revision", wantLive: 2},
		{name: "save then approval of a first revision", saveFirst: true, wantLive: 1},
	}
	for _, isolation := range []string{"read committed", "repeatable read"} {
		for _, tc := range cases {
			t.Run(isolation+"/"+tc.name, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				pool := openIsolationPool(t, ctx, isolation)
				tenantID := seedTenantWithUser(t, ctx, pool)
				store := NewStore(pool, postgres.NewTxManager(pool))
				actor := tenant.WithScope(ctx, tenant.Scope{UserID: tenantID, TenantID: tenantID, Role: "tenant_admin"})
				if tc.priorLive {
					if _, _, err := store.RecordApplied(actor, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 1}, "live"); err != nil {
						t.Fatal(err)
					}
				}
				pending, err := store.SubmitForApproval(actor, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 2}, "pending")
				if err != nil {
					t.Fatal(err)
				}
				approve := func(ctx context.Context) error {
					_, err := store.PublishOwn(ctx, pending.ID)
					return err
				}
				save := func(ctx context.Context) error {
					_, _, err := store.RecordApplied(ctx, ResourceFeatureFlagBundle, tenantID, map[string]any{"v": 3}, "applied")
					return err
				}
				first, second := approve, save
				if tc.saveFirst {
					first, second = save, approve
				}
				runOverlapping(t, ctx, pool, actor, first, second)
				if live := publishedNumbers(t, ctx, pool, tenantID); len(live) != 1 || live[0] != tc.wantLive {
					t.Fatalf("published revision numbers = %v, want only the last write [%d]", live, tc.wantLive)
				}
			})
		}
	}
}

func openIsolationPool(t *testing.T, ctx context.Context, isolation string) *pgxpool.Pool {
	cfg, err := pgxpool.ParseConfig(testutil.RequireIntegrationDB(t))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = isolation
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// seedTenantWithUser creates a tenant and a user of it sharing one id.
func seedTenantWithUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	id := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id,name) VALUES ($1::uuid,$1)`, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM code_revisions WHERE tenant_id = $1::uuid`,
			`DELETE FROM users WHERE id = $1`,
			`DELETE FROM tenants WHERE id = $1::uuid`,
		} {
			if _, err := pool.Exec(context.Background(), sql, id); err != nil {
				t.Logf("cleanup %q: %v", sql, err)
			}
		}
	})
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,tenant_id,email,password_hash,status)
		VALUES ($1,$2::uuid,$1 || '@example.test','x','active')`, id, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// runOverlapping runs first in a transaction it holds open until second is
// blocked behind it, then commits and waits for second.
func runOverlapping(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor context.Context, first, second func(context.Context) error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := first(db.ContextWithTx(actor, tx)); err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- second(actor) }()
	for blocked := false; !blocked; {
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid)))`, pid,
		).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			t.Fatalf("the second write finished while the first was still open: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("second write: %v", err)
	}
}

func publishedNumbers(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID string) []int {
	rows, err := pool.Query(ctx, `SELECT revision_number FROM code_revisions
		WHERE tenant_id = $1::uuid AND resource_type = $2 AND resource_id = $3 AND status = 'published'
		ORDER BY revision_number`, tenantID, ResourceFeatureFlagBundle, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var live []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		live = append(live, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return live
}
