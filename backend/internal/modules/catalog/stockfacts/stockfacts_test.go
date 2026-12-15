package stockfacts

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestProductTrackingQueryBatchesProductKeys(t *testing.T) {
	if !strings.Contains(ProductTrackingQuery, "unnest") {
		t.Fatal("ProductTracking must load flags in one query")
	}
	if strings.Count(ProductTrackingQuery, "JOIN products") != 1 {
		t.Fatal("ProductTracking should join products once for the whole key set")
	}
}

// Empty inputs answer without a query (the pool is nil here).
func TestEmptyInputsNeedNoQuery(t *testing.T) {
	p := New(nil)
	ctx := context.Background()
	if got, err := p.ProductTracking(ctx, "t", "c", nil); err != nil || len(got) != 0 {
		t.Fatalf("ProductTracking(no keys) = %v, %v", got, err)
	}
	if _, found, err := p.StyleWithVariants(ctx, "t", nil); found || err != nil {
		t.Fatalf("StyleWithVariants(no products) = %v, %v", found, err)
	}
	if got, err := p.ProductLabels(ctx, "t", nil); err != nil || len(got) != 0 {
		t.Fatalf("ProductLabels(no products) = %v, %v", got, err)
	}
	var _ plugincaps.CatalogStockFactsPort = p
}

// Inventory reads the stocked items by their json names
// (productfields.LowStockItemsCTE), and the threshold as decimal text, so it
// is compared exactly.
func TestStockedItemJSON(t *testing.T) {
	raw, err := json.Marshal(plugincaps.StockedItem{ProductID: "p", VariantID: "v", Name: "Shirt", VariantName: "S", SKU: "SHIRT-S", Threshold: "2.5"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"product_id":"p","variant_id":"v","name":"Shirt","variant_name":"S","sku":"SHIRT-S","threshold":"2.5"}`
	if string(raw) != want {
		t.Fatalf("json = %s, want %s", raw, want)
	}
	if !strings.Contains(StockedItemsQuery, "trim_scale(") {
		t.Fatal("thresholds must leave as exact decimal text")
	}
}
