package postal

import "testing"

func TestOf(t *testing.T) {
	for _, tc := range []struct {
		record map[string]any
		want   string
	}{
		{map[string]any{"address": " 12 Market Street ", "city": "Cairo", "country": "Egypt"}, "12 Market Street, Cairo, Egypt"},
		{map[string]any{"address": "5 Nile Road, Giza", "city": "giza", "country": nil}, "5 Nile Road, Giza"},
		{map[string]any{"address": "3 Damascus Street", "city": "Boston", "country": "US"}, "3 Damascus Street, Boston, US"},
		{map[string]any{"city": "Alexandria"}, "Alexandria"},
		{nil, ""},
	} {
		if got := Of(tc.record); got != tc.want {
			t.Errorf("Of(%v) = %q, want %q", tc.record, got, tc.want)
		}
	}
}

func TestDelivery(t *testing.T) {
	company := map[string]any{"address": "1 Head Office", "city": "Cairo"}
	order := map[string]any{"shipping_address": map[string]any{"name": "North warehouse", "address": "Gate 4, Industrial Zone"}}
	if got := Delivery(order, company); got != "North warehouse, Gate 4, Industrial Zone" {
		t.Errorf("order address = %q", got)
	}
	for _, blank := range []any{nil, map[string]any{}, map[string]any{"address": " "}} {
		if got := Delivery(map[string]any{"shipping_address": blank}, company); got != "1 Head Office, Cairo" {
			t.Errorf("without an order address = %q, want the company's", got)
		}
	}
}
