package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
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

// A price per case counts from one whole case, is taken before a price per
// piece when the order is by the case, and says what one unit comes to.
func TestBestPricePerPack(t *testing.T) {
	row := func(id string, price, from float64, unit string, size float64) map[string]any {
		out := map[string]any{"id": id, "unit_price": price, "min_quantity": from, "currency": "USD"}
		if size > 0 {
			out["unit_of_measure"], out["units_per_pack"] = unit, size
		}
		return out
	}
	rows := []map[string]any{
		row("piece", 2.5, 0, "", 0), row("piece by the hundred", 1.9, 100, "", 0),
		row("case", 25, 0, "Case", 12), row("ten cases", 24, 10, "Case", 12),
	}
	for name, tc := range map[string]struct {
		quantity float64
		unit     string
		want     string
	}{
		"pieces":                  {24, "", "piece"},
		"many pieces":             {240, "", "piece by the hundred"},
		"one case":                {12, "case", "case"},
		"ten cases":               {120, "Case", "ten cases"},
		"a pack it does not list": {12, "Pallet", "case"},
	} {
		got := bestPrice(rows, plugincaps.SupplierPriceQuery{Quantity: tc.quantity, Unit: tc.unit, Currency: "USD", Day: "2026-06-01"})
		if got == nil || got.ID != tc.want {
			t.Errorf("%s: %+v, want %s", name, got, tc.want)
		}
	}
	onlyCases := rows[2:]
	if got := bestPrice(onlyCases, plugincaps.SupplierPriceQuery{Quantity: 5, Currency: "USD"}); got != nil {
		t.Errorf("five pieces are not a case: %+v", got)
	}
	got := bestPrice(onlyCases, plugincaps.SupplierPriceQuery{Quantity: 12, Currency: "USD"})
	if got == nil || got.UnitPrice != 2.0833 || got.PackPrice != 25 || got.UnitsPerPack != 12 {
		t.Fatalf("price per case = %+v", got)
	}
	if got.PriceOf(12) != 25 || got.PriceOf(24) != 50 || got.PriceOf(6) != 12.5 {
		t.Errorf("prices of packs = %v %v %v", got.PriceOf(12), got.PriceOf(24), got.PriceOf(6))
	}
}

// priceList is a list of prices that, as the database does, takes at most 500
// values in one filter.
type priceList struct {
	plugincaps.CRUDPort
	rows []map[string]any
}

func (l priceList) ListData(_ context.Context, _ string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	asked := func(column string) []string { return filters[column].(map[string]any)["$in"].([]string) }
	if len(asked("vendor_id")) > 500 || len(asked("product_id")) > 500 {
		return nil, errors.New("exceeds 500 values")
	}
	var out []map[string]any
	for _, row := range l.rows {
		if slices.Contains(asked("vendor_id"), conv.AsString(row["vendor_id"])) && slices.Contains(asked("product_id"), conv.AsString(row["product_id"])) {
			out = append(out, row)
		}
	}
	return out[min(int(offset), len(out)):min(int(offset+limit), len(out))], nil
}

// The reorder plan of a large shop prices everything it is short of at once.
func TestSupplierPricesOfMoreThanOneFilterTakes(t *testing.T) {
	var list priceList
	queries := make([]plugincaps.SupplierPriceQuery, 1100)
	for i := range queries {
		vendor, product := fmt.Sprint("vendor-", i/2), fmt.Sprint("product-", i)
		queries[i] = plugincaps.SupplierPriceQuery{VendorID: vendor, ProductID: product, Quantity: 1, Currency: "USD", Day: "2026-06-01"}
		list.rows = append(list.rows, map[string]any{"id": product, "vendor_id": vendor, "product_id": product, "unit_price": 1.0, "currency": "USD"})
	}
	svc, _ := vendorsServiceWith(t)
	svc.deps.CRUD = list
	prices, err := svc.SupplierPrices(t.Context(), queries)
	if err != nil {
		t.Fatal(err)
	}
	for i, price := range prices {
		if price == nil || price.ID != queries[i].ProductID {
			t.Fatalf("price of %s = %+v", queries[i].ProductID, price)
		}
	}
}
