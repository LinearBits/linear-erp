package jobs

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type nullCompanyTenantRows struct {
	pgx.Rows
	tenants []string
	next    int
}

func (r *nullCompanyTenantRows) Next() bool { r.next++; return r.next <= len(r.tenants) }
func (r *nullCompanyTenantRows) Err() error { return nil }
func (r *nullCompanyTenantRows) Close()     {}
func (r *nullCompanyTenantRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.tenants[r.next-1]
	return nil
}

type zeroCountRow struct{}

func (zeroCountRow) Scan(dest ...any) error {
	*(dest[0].(*int64)) = 0
	return nil
}

// rlsScopePool records, per statement, whether its context lets the statement
// see rows of a table under FORCE ROW LEVEL SECURITY.
type rlsScopePool struct {
	dbpkg.Pool
	visible []bool
}

func (p *rlsScopePool) record(ctx context.Context) {
	scope := tenant.FromContext(ctx)
	p.visible = append(p.visible, scope.TenantID != "" || scope.IsPlatformSuperUser())
}

func (p *rlsScopePool) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	p.record(ctx)
	return &nullCompanyTenantRows{tenants: []string{"tenant-1"}}, nil
}

func (p *rlsScopePool) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	p.record(ctx)
	return zeroCountRow{}
}

func (p *rlsScopePool) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	p.record(ctx)
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

// The job context carries no tenant; the session tables are row-level secured,
// so every statement of the null-company cleanup needs a scope that sees rows.
func TestRunSessionCleanupNullCompany_RunsWithRowVisibility(t *testing.T) {
	pool := &rlsScopePool{}

	hookCalled := false
	hook := func(hookCtx context.Context, _ dbpkg.Pool) bool {
		hookCalled = true
		scope := tenant.FromContext(hookCtx)
		if scope.TenantID == "" && !scope.IsPlatformSuperUser() {
			t.Fatal("null-company hook ran without bypass scope")
		}
		return false
	}
	if runSessionCleanupNullCompany(context.Background(), pool, slog.Default(), hook) {
		t.Fatal("expected no failures")
	}
	if !hookCalled {
		t.Fatal("expected injected null-company hook to be called")
	}
	if len(pool.visible) != 2 {
		t.Fatalf("ran %d statements, want the tenant listing and one per-tenant update", len(pool.visible))
	}
	for i, visible := range pool.visible {
		if !visible {
			t.Fatalf("statement %d ran without a tenant or bypass scope: it matches no row under RLS", i)
		}
	}
}
