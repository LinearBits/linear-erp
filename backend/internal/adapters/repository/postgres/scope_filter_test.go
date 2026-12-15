package postgres

import (
	"reflect"
	"testing"
)

func TestAppendRecordScopeFiltersBindsOwnersAndPreservesArguments(t *testing.T) {
	backing := []any{"tenant", "company", "untouched"}
	q, args := AppendRecordScopeFilters("SELECT * FROM invoices WHERE tenant_id=$1 AND company_id=$2", backing[:2], "Invoice", map[string]any{
		"created_by":  "owner' OR TRUE --",
		"customer_id": "customer-1",
	})
	if q != `SELECT * FROM invoices WHERE tenant_id=$1 AND company_id=$2 AND "created_by" = $3 AND "customer_id" = $4` {
		t.Fatalf("unexpected scope SQL: %s", q)
	}
	if !reflect.DeepEqual(args, []any{"tenant", "company", "owner' OR TRUE --", "customer-1"}) {
		t.Fatalf("scope arguments: %#v", args)
	}
	if backing[2] != "untouched" {
		t.Fatal("scope arguments mutated the caller's backing array")
	}
}
