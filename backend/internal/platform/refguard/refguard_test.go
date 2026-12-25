package refguard

import (
	"context"
	"testing"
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
