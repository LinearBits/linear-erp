package service

import "testing"

func TestInvoiceTaxBaseSplitsTaxedAndExemptLines(t *testing.T) {
	cases := []struct {
		name            string
		inv             map[string]any
		taxable, exempt float64
	}{
		{
			// POS sale: line totals are net of line and cart discounts; the
			// invoice subtotal (1620) is before the 90 discount.
			name: "pos lines",
			inv: map[string]any{"subtotal": 1620.0, "discount": 90.0, "tax": 186.2, "items": []any{
				map[string]any{"line_total": "360", "tax_total": "50.4"},
				map[string]any{"line_total": "850", "tax_total": "119"},
				map[string]any{"line_total": "120", "tax_total": "16.8"},
				map[string]any{"line_total": "200", "tax_total": "0"},
			}},
			taxable: 1330, exempt: 200,
		},
		{
			name: "document lines",
			inv: map[string]any{"subtotal": 6250.0, "tax": 791.0, "items": []any{
				map[string]any{"subtotal": 2250.0, "tax_amount": 315.0},
				map[string]any{"subtotal": 3400.0, "tax_amount": 476.0},
				map[string]any{"subtotal": 600.0, "tax_amount": 0.0},
			}},
			taxable: 5650, exempt: 600,
		},
		{
			// A 10% header discount is spread over the lines pro rata.
			name: "document header discount",
			inv: map[string]any{"subtotal": 900.0, "discount": 100.0, "tax": 84.0, "items": []any{
				map[string]any{"subtotal": 600.0, "tax_amount": 84.0},
				map[string]any{"subtotal": 400.0, "tax_amount": 0.0},
			}},
			taxable: 540, exempt: 360,
		},
		{name: "no lines, taxed", inv: map[string]any{"subtotal": 100.0, "tax": 14.0}, taxable: 100},
		{name: "no lines, untaxed", inv: map[string]any{"subtotal": 100.0, "tax": 0.0}, exempt: 100},
	}
	for _, tc := range cases {
		taxable, exempt := invoiceTaxBase(tc.inv, 2)
		if taxable != tc.taxable || exempt != tc.exempt {
			t.Errorf("%s: got taxable %v exempt %v, want %v / %v", tc.name, taxable, exempt, tc.taxable, tc.exempt)
		}
	}
}

func TestInvoiceTaxBaseRoundsInTheInvoiceCurrency(t *testing.T) {
	// A third of 10 is 3.333…: 3.333 in KWD (3 decimals), 3 in JPY (none).
	inv := map[string]any{"subtotal": 10.0, "tax": 0.5, "items": []any{
		map[string]any{"subtotal": 10.0, "tax_amount": 0.5},
		map[string]any{"subtotal": 20.0, "tax_amount": 0.0},
	}}
	if taxable, exempt := invoiceTaxBase(inv, 3); taxable != 3.333 || exempt != 6.667 {
		t.Fatalf("KWD: got %v / %v, want 3.333 / 6.667", taxable, exempt)
	}
	if taxable, exempt := invoiceTaxBase(inv, 0); taxable != 3 || exempt != 7 {
		t.Fatalf("JPY: got %v / %v, want 3 / 7", taxable, exempt)
	}
}
