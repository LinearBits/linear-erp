//go:build integration

package outbox

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Reading across tenants takes a BYPASSRLS role, not a session setting. A
// tenant session that sets the retired app.bypass_rls still sees only its own
// tenant, and the outbox poller, a cross-tenant platform job, still drains
// every tenant on the bypass pool.
func TestRLSBypassSettingNoLongerCrossesTenants_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantRole := testutil.OpenIntegrationRLSPool(t, ctx)

	evtType := events.Type("test.rls.bypass_role." + uuid.NewString())
	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	for _, id := range []string{tenantA, tenantB} {
		if err := NewPostgresOutbox(admin).Enqueue(ctx, events.Event{
			Type: evtType, TenantID: id, CompanyID: "company-rls-bypass", EntityID: uuid.NewString(),
			Payload: map[string]any{"k": "v"}, Timestamp: time.Now(),
		}); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM `+outboxTable+` WHERE event_type = $1`, string(evtType))
	})

	count := func(t *testing.T, queryRow func(context.Context, string, ...any) pgx.Row, tenantID string) int {
		t.Helper()
		var n int
		if err := queryRow(ctx, `SELECT count(*) FROM `+outboxTable+` WHERE event_type = $1 AND tenant_id = $2`,
			string(evtType), tenantID).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	t.Run("a session SET reads only the scoped tenant", func(t *testing.T) {
		conn, err := tenantRole.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		defer func() { _, _ = conn.Exec(context.Background(), `RESET ALL`) }()
		if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', $1, false)`, tenantA); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, `SET app.bypass_rls = 'true'`); err != nil {
			t.Fatal(err)
		}
		if n := count(t, conn.QueryRow, tenantB); n != 0 {
			t.Fatalf("tenant A's session read %d of tenant B's rows", n)
		}
		if n := count(t, conn.QueryRow, tenantA); n != 1 {
			t.Fatalf("tenant A's session read %d of its own rows, want 1", n)
		}
	})

	t.Run("a SET LOCAL in a transaction reads only the scoped tenant", func(t *testing.T) {
		tx, err := tenantRole.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SET LOCAL app.bypass_rls = 'true'`); err != nil {
			t.Fatal(err)
		}
		if n := count(t, tx.QueryRow, tenantB); n != 0 {
			t.Fatalf("tenant A's transaction read %d of tenant B's rows", n)
		}
	})

	t.Run("a bypass scope on the tenant role is refused", func(t *testing.T) {
		tx, err := tenantRole.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if err := tenant.ApplyRLSSession(tenant.BypassContext(ctx), tx); !errors.Is(err, tenant.ErrBypassRoleRequired) {
			t.Fatalf("ApplyRLSSession on a NOBYPASSRLS role = %v, want ErrBypassRoleRequired", err)
		}
		if _, err := db.NewRLSPool(tenantRole).Begin(tenant.BypassContext(ctx)); !errors.Is(err, db.ErrNoBypassPool) {
			t.Fatalf("RLSPool without a bypass pool = %v, want ErrNoBypassPool", err)
		}
	})

	t.Run("the outbox poller drains every tenant on the bypass pool", func(t *testing.T) {
		pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
		bypassCtx := tenant.BypassContext(ctx)

		tx, err := pool.Begin(bypassCtx)
		if err != nil {
			t.Fatalf("begin on the bypass pool: %v", err)
		}
		var role string
		if err := tx.QueryRow(bypassCtx, `SELECT current_user`).Scan(&role); err != nil {
			t.Fatal(err)
		}
		a, b := count(t, tx.QueryRow, tenantA), count(t, tx.QueryRow, tenantB)
		_ = tx.Rollback(context.Background())
		if a != 1 || b != 1 {
			t.Fatalf("the bypass pool (role %s) read %d and %d rows, want 1 of each tenant", role, a, b)
		}

		var mu sync.Mutex
		seen := map[string]bool{}
		bus := events.NewBus()
		bus.Subscribe(evtType, "rls-bypass-role-test", func(_ context.Context, e events.Event) error {
			mu.Lock()
			defer mu.Unlock()
			seen[e.TenantID] = true
			return nil
		})
		poller := NewPostgresOutbox(pool)
		for deadline := time.Now().Add(30 * time.Second); ; {
			if _, err := poller.drainAvailableBatches(bypassCtx, bus, 50); err != nil {
				t.Fatalf("drain: %v", err)
			}
			mu.Lock()
			done := seen[tenantA] && seen[tenantB]
			mu.Unlock()
			if done {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the poller delivered tenants %v, want %s and %s", seen, tenantA, tenantB)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
}
