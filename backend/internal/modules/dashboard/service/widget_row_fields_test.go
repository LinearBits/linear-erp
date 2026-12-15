package service

import (
	"slices"
	"testing"
)

// A pivot of invoices by invoice_type, or a time series on invoice_date, reads
// columns the lean invoice row does not carry: the widget query must ask for
// the fields the widget's settings name.
func TestWidgetRowFields(t *testing.T) {
	cases := []struct {
		name   string
		config map[string]any
		want   []string
	}{
		{"no fields named", map[string]any{"entity": "Invoice", "limit": 10.0}, nil},
		{"entity list keeps exactly its columns", map[string]any{"columns": []any{"invoice_number", "total"}}, []string{"invoice_number", "total"}},
		{
			"pivot rows, cols and measures",
			map[string]any{"rows": []any{"invoice_type"}, "cols": []any{"status"}, "measures": []any{map[string]any{"field": "balance_due", "agg": "sum"}}},
			[]string{"invoice_type", "status", "balance_due", "id", "name", "total", "created_at"},
		},
		{
			"time series date and value",
			map[string]any{"dateField": "invoice_date", "valueField": "total"},
			[]string{"invoice_date", "total", "id", "name", "status", "created_at"},
		},
		{
			"alert list status and title",
			map[string]any{"statusField": "approval_status", "titleField": "po_number"},
			[]string{"approval_status", "po_number", "id", "name", "status", "total", "created_at"},
		},
		{"unsafe names are dropped", map[string]any{"columns": []any{"total", "__full_row", "a.b", 7.0}}, []string{"total"}},
	}
	for _, tc := range cases {
		if got := widgetRowFields(tc.config); !slices.Equal(got, tc.want) {
			t.Errorf("%s: fields = %v, want %v", tc.name, got, tc.want)
		}
	}
}
