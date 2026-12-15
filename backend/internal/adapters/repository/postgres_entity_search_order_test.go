package repository

import "testing"

func TestSearchOrderBy(t *testing.T) {
	if got := searchOrderBy([]string{"name", "created_at", "id"}); got != "created_at DESC NULLS LAST, id" {
		t.Fatalf("order = %q", got)
	}
	if got := normalizeSearchFields(nil); len(got) != 5 {
		t.Fatalf("defaults = %v", got)
	}
}

// The search queries pass the table's columns as getTableColumns returns
// them: double-quoted.
func TestSearchOrderByReadsQuotedColumns(t *testing.T) {
	tests := []struct {
		name    string
		columns []string
		want    string
	}{
		{name: "created", columns: []string{`"id"`, `"name"`, `"created_at"`, `"updated_at"`}, want: "created_at DESC NULLS LAST, id"},
		{name: "tenant first", columns: []string{`"tenant_id"`, `"id"`, `"updated_at"`}, want: "updated_at DESC NULLS LAST, id"},
		{name: "id only", columns: []string{`"tenant_id"`, `"id"`}, want: "id"},
		{name: "neither", columns: []string{`"tenant_id"`, `"key"`}, want: `"tenant_id"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := searchOrderBy(tt.columns); got != tt.want {
				t.Fatalf("searchOrderBy() = %q, want %q", got, tt.want)
			}
		})
	}
}
