package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stockedFacts struct {
	plugincaps.CatalogStockFactsPort
	items []plugincaps.StockedItem
}

func (f stockedFacts) StockedItems(context.Context, string, string) ([]plugincaps.StockedItem, error) {
	return f.items, nil
}

// Without catalog there are no sellable items, and the items parameter is an
// empty list, not null (jsonb_to_recordset refuses null).
func TestStockedItemsWithoutCatalog(t *testing.T) {
	ctx := context.Background()
	unavailable := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return nil, false, nil }
	for name, source := range map[string]StockFactsSource{"unavailable": unavailable, "unset": nil} {
		items, err := StockedItems(ctx, source, "t", "c")
		if err != nil || len(items) != 0 {
			t.Fatalf("%s catalog: %v, %v; want no items", name, items, err)
		}
		param, err := LowStockItemsParam(items)
		if err != nil || param != "[]" {
			t.Fatalf("%s catalog: param %q, %v; want []", name, param, err)
		}
	}
	boom := errors.New("catalog down")
	failing := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return nil, false, boom }
	if _, err := StockedItems(ctx, failing, "t", "c"); !errors.Is(err, boom) {
		t.Fatalf("resolve error = %v, want it passed on", err)
	}
	one := []plugincaps.StockedItem{{ProductID: "p1", Name: "Soap", Threshold: "2.5"}}
	source := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return stockedFacts{items: one}, true, nil
	}
	if items, err := StockedItems(ctx, source, "t", "c"); err != nil || !slices.Equal(items, one) {
		t.Fatalf("catalog items = %v, %v; want %v", items, err, one)
	}
}

// The items parameter carries every column the low-stock rule declares for
// it, by the same names, and the threshold as a string so it stays exact.
func TestLowStockItemsParamMatchesTheRule(t *testing.T) {
	param, err := LowStockItemsParam([]plugincaps.StockedItem{{ProductID: "p", VariantID: "v", Name: "Shirt", VariantName: "S", SKU: "SHIRT-S", Threshold: "2.5"}})
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(param), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("param %s: %v", param, err)
	}
	if rows[0]["threshold"] != "2.5" {
		t.Fatalf("threshold = %#v, want the string 2.5", rows[0]["threshold"])
	}
	record := regexp.MustCompile(`AS t\(([^)]*)\)`).FindStringSubmatch(productfields.LowStockItemsCTE(1, 0))
	if record == nil {
		t.Fatal("the low-stock rule declares no items record")
	}
	var columns []string
	for _, col := range regexp.MustCompile(`(\w+) (?:text|numeric)`).FindAllStringSubmatch(record[1], -1) {
		columns = append(columns, col[1])
	}
	var keys []string
	for k := range rows[0] {
		keys = append(keys, k)
	}
	slices.Sort(columns)
	slices.Sort(keys)
	if !slices.Equal(columns, keys) {
		t.Fatalf("rule columns %v, item json keys %v", columns, keys)
	}
}
