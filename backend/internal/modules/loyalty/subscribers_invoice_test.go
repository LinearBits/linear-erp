package loyalty

import (
	"testing"
)

func TestIsEligibleLoyaltyInvoice(t *testing.T) {
	for _, tc := range []struct {
		name string
		inv  map[string]any
		want bool
	}{
		{"nil invoice", nil, false},
		{"standard sales invoice", map[string]any{"invoice_type": "sales", "customer_id": "c1"}, true},
		{"layaway sales invoice with sales_order_id", map[string]any{"invoice_type": "sales", "customer_id": "c1", "sales_order_id": "so-1"}, true},
		{"pos sale invoice skipped", map[string]any{"invoice_type": "sales", "customer_id": "c1", "sale_id": "sale-1"}, false},
		{"opening balance invoice skipped", map[string]any{"invoice_type": "sales", "customer_id": "c1", "is_opening": true}, false},
		{"purchase bill skipped", map[string]any{"invoice_type": "purchase", "customer_id": "c1"}, false},
		{"credit note skipped", map[string]any{"invoice_type": "credit_note", "customer_id": "c1"}, false},
		{"missing customer skipped", map[string]any{"invoice_type": "sales"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEligibleLoyaltyInvoice(tc.inv); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCreditNoteShare(t *testing.T) {
	inv := map[string]any{"total": 115.0, "tax": 15.0}
	if got := creditNoteShare(map[string]any{"total": 57.5, "tax": 7.5}, inv); got != 0.5 {
		t.Fatalf("partial credit share = %v, want 0.5", got)
	}
	if got := creditNoteShare(map[string]any{"total": 200.0, "tax": 0.0}, inv); got != 1 {
		t.Fatalf("over-credit share = %v, want 1", got)
	}
	if got := creditNoteShare(map[string]any{"total": 0.0}, inv); got != 0 {
		t.Fatalf("zero credit share = %v, want 0", got)
	}
}
