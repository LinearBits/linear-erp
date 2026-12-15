package repository

import "testing"

func TestSearchOrderByUsesAvailableStableColumns(t *testing.T) {
	tests := []struct {
		name    string
		columns []string
		want    string
	}{
		{name: "created", columns: []string{"id", "created_at", "updated_at"}, want: "created_at DESC NULLS LAST, id"},
		{name: "updated", columns: []string{"id", "updated_at"}, want: "updated_at DESC NULLS LAST, id"},
		{name: "id", columns: []string{"id", "rendered_at"}, want: "id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := searchOrderBy(tt.columns); got != tt.want {
				t.Fatalf("searchOrderBy() = %q, want %q", got, tt.want)
			}
		})
	}
}
