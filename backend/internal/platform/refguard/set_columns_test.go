package refguard

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// recordingQuerier answers the referenced-values read with values and records
// every statement Exec runs.
type recordingQuerier struct {
	values []any
	execs  []string
}

type valuesRow struct{ values []any }

func (r valuesRow) Scan(dest ...any) error {
	for i := range dest {
		*(dest[i].(*any)) = r.values[i]
	}
	return nil
}

func (q *recordingQuerier) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	q.execs = append(q.execs, sql)
	return pgconn.CommandTag{}, nil
}
func (q *recordingQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return valuesRow{q.values}
}
func (q *recordingQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func boundGuard(src Querier, refs ...Ref) *Guard {
	g := &Guard{TTL: time.Hour}
	g.Bind(src)
	g.mu.Lock()
	g.index, g.loadedAt = NewIndex(refs), time.Now()
	g.mu.Unlock()
	return g
}

// Postgres 15 writes ON DELETE SET NULL (customer_id) for a composite key
// that clears only the customer: deleting a customer must leave the user's
// tenant_id as it is, not move the account out of its workspace.
func TestSetNullColumnListClearsOnlyTheListedColumns(t *testing.T) {
	ref, err := Parse("users", "users_customer_tenant_fkey",
		"FOREIGN KEY (tenant_id, customer_id) REFERENCES customers(tenant_id, id) ON DELETE SET NULL (customer_id)")
	if err != nil {
		t.Fatal(err)
	}
	if ref.OnDelete != "SET NULL" || len(ref.SetColumns) != 1 || ref.SetColumns[0] != "customer_id" {
		t.Fatalf("SET NULL column list misread: %+v", ref)
	}
	q := &recordingQuerier{values: []any{"tenant-1", "cust-1"}}
	if err := boundGuard(q, ref).BeforeHardDelete(context.Background(), q, "customers", "cust-1"); err != nil {
		t.Fatal(err)
	}
	var update string
	for _, sql := range q.execs {
		if strings.HasPrefix(sql, "UPDATE") {
			update = sql
		}
	}
	if !strings.Contains(update, `SET "customer_id" = NULL WHERE`) || strings.Contains(update, `"tenant_id" = NULL`) {
		t.Fatalf("delete cleared the wrong columns: %q", update)
	}

	plain, err := Parse("users", "fk", "FOREIGN KEY (tenant_id, customer_id) REFERENCES customers(tenant_id, id) ON DELETE SET NULL DEFERRABLE")
	if err != nil || len(plain.SetColumns) != 0 {
		t.Fatalf("a SET NULL without a column list clears every key column: %+v, %v", plain, err)
	}
	if _, err := Parse("users", "fk", "FOREIGN KEY (tenant_id, customer_id) REFERENCES customers(tenant_id, id) ON DELETE SET NULL (email)"); err == nil {
		t.Fatal("a SET NULL column outside the key must be refused")
	}
}
