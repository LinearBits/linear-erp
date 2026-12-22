package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestBestPrice(t *testing.T) {
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	price := func(id string, amount, from float64, extra map[string]any) map[string]any {
		row := map[string]any{"id": id, "unit_price": amount, "min_quantity": from, "currency": "USD"}
		for k, v := range extra {
			row[k] = v
		}
		return row
	}
	rows := []map[string]any{
		price("base", 10, 0, nil),
		price("next year", 11, 0, map[string]any{"valid_from": day("2027-01-01")}),
		price("march offer", 8, 0, map[string]any{"valid_from": day("2026-03-01"), "valid_to": day("2026-03-31")}),
		price("by the hundred", 9, 100, nil),
		price("large", 12, 0, map[string]any{"product_variant_id": "large"}),
		price("euros", 7, 0, map[string]any{"currency": "EUR"}),
	}
	for name, tc := range map[string]struct {
		q    plugincaps.SupplierPriceQuery
		want string
	}{
		"an ordinary day":                  {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD", Day: "2026-06-01"}, "base"},
		"the first day of an offer":        {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD", Day: "2026-03-01"}, "march offer"},
		"the last day of an offer":         {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD", Day: "2026-03-31"}, "march offer"},
		"after the offer":                  {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD", Day: "2026-04-01"}, "base"},
		"a new price replaces the old one": {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD", Day: "2027-01-01"}, "next year"},
		"a quantity break":                 {plugincaps.SupplierPriceQuery{Quantity: 100, Currency: "USD", Day: "2026-06-01"}, "by the hundred"},
		"just under the break":             {plugincaps.SupplierPriceQuery{Quantity: 99.9, Currency: "USD", Day: "2026-06-01"}, "base"},
		"the variant's own price":          {plugincaps.SupplierPriceQuery{Quantity: 500, VariantID: "large", Currency: "USD", Day: "2026-06-01"}, "large"},
		"another variant":                  {plugincaps.SupplierPriceQuery{Quantity: 5, VariantID: "small", Currency: "USD", Day: "2026-06-01"}, "base"},
		"another currency":                 {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "EUR", Day: "2026-06-01"}, "euros"},
		"a currency without prices":        {plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "GBP", Day: "2026-06-01"}, ""},
	} {
		got := ""
		if p := bestPrice(rows, tc.q); p != nil {
			got = p.ID
		}
		if got != tc.want {
			t.Errorf("%s: price %q, want %q", name, got, tc.want)
		}
	}
}
