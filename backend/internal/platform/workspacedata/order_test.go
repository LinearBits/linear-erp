package workspacedata

import (
	"reflect"
	"testing"
)

func tablesNamed(names ...string) []table {
	out := make([]table, 0, len(names))
	for _, name := range names {
		out = append(out, table{Name: name})
	}
	return out
}

func TestEraseOrder_RowsGoBeforeTheRowsTheyPointAt(t *testing.T) {
	tables := tablesNamed("companies", "customers", "employees", "departments", "sales", "sale_items")
	refs := []reference{
		{"customers", "companies"},
		{"sale_items", "sales"},
		{"sales", "customers"},
		{"sales", "companies"},
		{"employees", "departments"},
		{"departments", "employees"},
		{"employees", "companies"},
		{"employees", "employees"},
		{"sales", "a_table_of_the_host"},
	}
	groups := eraseOrder(tables, refs)

	place := map[string]int{}
	for i, group := range groups {
		for _, name := range group {
			place[name] = i
		}
	}
	if len(place) != len(tables) {
		t.Fatalf("groups = %v, want every table once", groups)
	}
	for _, ref := range refs {
		from, okFrom := place[ref.From]
		to, okTo := place[ref.To]
		if okFrom && okTo && from > to {
			t.Errorf("%s goes after %s: %v", ref.From, ref.To, groups)
		}
	}
	if !reflect.DeepEqual(groups[place["employees"]], []string{"departments", "employees"}) {
		t.Errorf("employees and departments point at each other and must go together: %v", groups)
	}
	if !reflect.DeepEqual(groups, eraseOrder(tables, refs)) {
		t.Error("the order changes between two runs on the same tables")
	}
}

func TestEraseOrder_JournalsGoWithTheirLines(t *testing.T) {
	groups := eraseOrder(tablesNamed("journals", "transaction_ledgers"), nil)
	if !reflect.DeepEqual(groups, [][]string{{"journals", "transaction_ledgers"}}) {
		t.Fatalf("groups = %v", groups)
	}
}
