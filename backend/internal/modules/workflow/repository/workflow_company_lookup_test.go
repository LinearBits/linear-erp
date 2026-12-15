package repository

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyIDRow is a pgx.Row fake for GetWorkflowCompanyID's SELECT.
type companyIDRow struct {
	companyID string
	err       error
}

func (r companyIDRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*string)) = r.companyID
	return nil
}

// companyIDPool is a minimal db.Pool fake that records the tenant.Scope in
// effect for the QueryRow call and the bind args used.
type companyIDPool struct {
	row   companyIDRow
	args  []any
	scope tenant.Scope
}

func (p *companyIDPool) QueryRow(ctx context.Context, _ string, args ...any) pgx.Row {
	p.args = args
	p.scope = tenant.FromContext(ctx)
	return p.row
}

func (p *companyIDPool) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (p *companyIDPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}
func (p *companyIDPool) Begin(context.Context) (pgx.Tx, error)                  { return nil, nil }
func (p *companyIDPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }

// Repair 57 (Phase 3, "public entry points"): GetWorkflowCompanyID backs
// public trigger handlers that know a workflow id and tenant id but not the
// company id yet. workflows is FORCE ROW LEVEL SECURITY, so this lookup must
// bypass RLS (while still filtering by the caller-supplied tenantID) or it
// silently matches zero rows.
func TestGetWorkflowCompanyID_BypassesRLSButFiltersByTenant(t *testing.T) {
	pool := &companyIDPool{row: companyIDRow{companyID: "company-1"}}
	store := NewWorkflowStore(pool)

	got, err := store.GetWorkflowCompanyID(context.Background(), "wf-1", "tenant-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "company-1" {
		t.Fatalf("got company id %q, want company-1", got)
	}
	if !pool.scope.IsSuperAdmin() {
		t.Fatalf("expected RLS bypass scope, got %+v", pool.scope)
	}
	if len(pool.args) != 2 || pool.args[0] != "wf-1" || pool.args[1] != "tenant-1" {
		t.Fatalf("expected query args (wf-1, tenant-1), got %+v", pool.args)
	}
}

func TestGetWorkflowCompanyID_NoRowsReturnsNotFound(t *testing.T) {
	pool := &companyIDPool{row: companyIDRow{err: pgx.ErrNoRows}}
	store := NewWorkflowStore(pool)

	if _, err := store.GetWorkflowCompanyID(context.Background(), "wf-missing", "tenant-1"); err == nil {
		t.Fatal("expected not-found error")
	}
}
