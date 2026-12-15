package service

import "testing"

func TestInvoiceEnforcesCreditLimit(t *testing.T) {
	cases := []struct {
		name string
		row  map[string]any
		want bool
	}{
		{"direct sales invoice", map[string]any{"invoice_type": "sales"}, true},
		{"POS sale invoice", map[string]any{"invoice_type": "sales", "sale_id": "s1"}, false},
		{"sales order invoice", map[string]any{"invoice_type": "sales", "sales_order_id": "so1"}, false},
		{"credit note", map[string]any{"invoice_type": "credit_note"}, false},
		{"supplier bill", map[string]any{"invoice_type": "purchase"}, false},
	}
	for _, tc := range cases {
		if got := invoiceEnforcesCreditLimit(tc.row); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
