package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// failingColumnLookupPool fails every information_schema column lookup, as a
// reset connection does.
type failingColumnLookupPool struct{ *recordingPool }

func (p failingColumnLookupPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "information_schema.columns") {
		return nil, errorString("connection reset by peer")
	}
	return p.recordingPool.Query(ctx, sql, args...)
}

// A failed column lookup used to read as "no such column", so the filter key
// was dropped and that one query ran without the predicate: the tenant, the
// company, or a portal customer's own rows.
func TestDropUnknownFilterColumnsKeepsAKeyItCouldNotLookUp(t *testing.T) {
	ctx := context.Background()
	newFilters := func() map[string]any {
		return map[string]any{"tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "no_such_column": "x"}
	}

	failing := &PostgresEntityRepository{db: failingColumnLookupPool{&recordingPool{}}}
	filters := newFilters()
	failing.dropUnknownFilterColumns(ctx, "sales", filters)
	for _, key := range []string{"tenant_id", "company_id", "customer_id", "no_such_column"} {
		if _, kept := filters[key]; !kept {
			t.Errorf("%s was dropped although its column lookup failed", key)
		}
	}

	working := &PostgresEntityRepository{db: &recordingPool{columns: map[string]bool{
		"tenant_id": true, "company_id": true, "customer_id": true,
	}}}
	filters = newFilters()
	working.dropUnknownFilterColumns(ctx, "sales", filters)
	if _, kept := filters["no_such_column"]; kept {
		t.Error("a key that is known not to be a column must still be dropped")
	}
	if len(filters) != 3 {
		t.Errorf("filters = %v, want the three real columns", filters)
	}
}

// A list in count_mode=pending asks for the newest updated_at to build its
// ETag. Tables without the column (entity revisions, payslip lines, webhook
// logs, role permissions) answered with a failed statement and an error log on
// every request.
func TestMaxUpdatedAtSkipsATableWithoutTheColumn(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})
	ranMax := func(pool *recordingPool) bool {
		for _, sql := range pool.querySQL {
			if strings.Contains(sql, "max(updated_at)") {
				return true
			}
		}
		return false
	}

	without := &recordingPool{columns: map[string]bool{"tenant_id": true, "company_id": true}}
	at, err := (&PostgresEntityRepository{db: without}).MaxUpdatedAt(ctx, "Sale", map[string]any{})
	if at != nil || err != nil || ranMax(without) {
		t.Fatalf("no updated_at column: at=%v err=%v ranMax=%v, want no version and no statement", at, err, ranMax(without))
	}

	with := &recordingPool{columns: map[string]bool{"tenant_id": true, "company_id": true, "updated_at": true}}
	if _, err := (&PostgresEntityRepository{db: with}).MaxUpdatedAt(ctx, "Sale", map[string]any{}); err != nil || !ranMax(with) {
		t.Fatalf("updated_at column present: err=%v ranMax=%v, want the statement to run", err, ranMax(with))
	}
}
