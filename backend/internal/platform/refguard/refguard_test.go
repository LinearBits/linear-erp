package refguard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestParseReadsPostgresDefinitions(t *testing.T) {
	ref, err := Parse("invoices", "invoices_customer_id_fkey", "FOREIGN KEY (customer_id) REFERENCES customers(id)")
	if err != nil {
		t.Fatal(err)
	}
	if ref.RefTable != "customers" || ref.Columns[0] != "customer_id" || ref.RefColumns[0] != "id" || ref.OnDelete != "NO ACTION" {
		t.Fatalf("unexpected ref %+v", ref)
	}
	ref, err = Parse("cash_movements", "cash_movements_employee_id_fkey",
		"FOREIGN KEY (employee_id, tenant_id) REFERENCES people.employees(id, tenant_id) ON UPDATE CASCADE ON DELETE SET NULL DEFERRABLE")
	if err != nil {
		t.Fatal(err)
	}
	if ref.RefTable != "employees" || len(ref.Columns) != 2 || ref.OnDelete != "SET NULL" {
		t.Fatalf("schema-qualified, composite, SET NULL key misread: %+v", ref)
	}
	for _, bad := range []string{
		"CHECK (amount > 0)",
		"FOREIGN KEY (a, b) REFERENCES x(id)",
		`FOREIGN KEY ("weird name") REFERENCES x(id)`,
	} {
		if _, err := Parse("t", "c", bad); err == nil {
			t.Fatalf("Parse(%q) should fail", bad)
		}
	}
}

func TestIndexAndUnboundGuard(t *testing.T) {
	ix := NewIndex([]Ref{
		{Table: "invoices", RefTable: "customers", Columns: []string{"customer_id"}, RefColumns: []string{"id"}},
		{Table: "loyalty_accounts", RefTable: "customers", Columns: []string{"customer_id"}, RefColumns: []string{"id"}},
	})
	if ix.Len() != 2 || len(ix.byRefTable["customers"]) != 2 || len(ix.byTable["invoices"]) != 1 {
		t.Fatalf("index misbuilt: %+v", ix)
	}
	if (*Index)(nil).Len() != 0 {
		t.Fatal("a nil index is empty")
	}
	g := &Guard{}
	// Unbound: no database reads, nothing enforced.
	if err := g.CheckWrite(context.Background(), nil, "invoices", map[string]any{"customer_id": "c1"}); err != nil {
		t.Fatal(err)
	}
	if err := g.BeforeHardDelete(context.Background(), nil, "customers", "c1"); err != nil {
		t.Fatal(err)
	}
}

func TestMatchClauseAndBare(t *testing.T) {
	if got := matchClause([]string{"id", "tenant_id"}, 1); got != `"id" = $1 AND "tenant_id" = $2` {
		t.Fatalf("matchClause = %q", got)
	}
	if bare("commerce.sales") != "sales" || bare("sales") != "sales" {
		t.Fatal("bare strips a schema")
	}
}

// blockingSource answers Load's first query only once released.
type blockingSource struct {
	release chan struct{}
	calls   chan struct{}
}

type blockedRow struct{ src *blockingSource }

func (r blockedRow) Scan(dest ...any) error {
	r.src.calls <- struct{}{}
	<-r.src.release
	*(dest[0].(*bool)) = false // no archive: an empty index
	return nil
}

func (s *blockingSource) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (s *blockingSource) QueryRow(context.Context, string, ...any) pgx.Row { return blockedRow{s} }
func (s *blockingSource) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

// A reload never makes a write wait: while one caller reloads, the others
// keep the index they had.
func TestGuardServesTheStaleIndexWhileOneCallerReloads(t *testing.T) {
	src := &blockingSource{release: make(chan struct{}), calls: make(chan struct{}, 4)}
	g := &Guard{TTL: time.Nanosecond}
	g.Bind(src)
	stale := NewIndex([]Ref{{Table: "time_logs", RefTable: "tasks", Columns: []string{"task_id"}, RefColumns: []string{"id"}}})
	g.mu.Lock()
	g.index, g.loadedAt = stale, time.Now().Add(-time.Hour)
	g.mu.Unlock()

	done := make(chan *Index)
	go func() {
		ix, _ := g.current(context.Background())
		done <- ix
	}()
	<-src.calls // the reload is in flight, blocked on the database
	ix, err := g.current(context.Background())
	if err != nil || ix != stale {
		t.Fatalf("a second caller during the reload got %v, %v; want the stale index at once", ix, err)
	}
	close(src.release)
	if fresh := <-done; fresh == stale || fresh.Len() != 0 {
		t.Fatalf("the reloading caller got %v, want the reloaded (empty) index", fresh)
	}
}
