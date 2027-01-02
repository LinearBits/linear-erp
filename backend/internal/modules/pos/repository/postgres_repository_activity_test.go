package repository

import (
	"strings"
	"testing"
)

func TestListFrequentProductsSQL_ProjectsCatalogNotStar(t *testing.T) {
	if strings.Contains(frequentProductsSQL, "p.*") {
		t.Fatal("ListFrequentProducts must not select p.*")
	}
	if strings.Contains(frequentProductsSQL, "cost_price") {
		t.Fatal("ListFrequentProducts must not project cost_price")
	}
	for _, col := range []string{"p.id", "p.name", "p.sku", "p.barcode", "p.price", "p.tax_rate", "p.tax_category"} {
		if !strings.Contains(frequentProductsSQL, col) {
			t.Fatalf("missing catalog column %s", col)
		}
	}
}

// The till's frequent list holds only what it can sell, as the catalog lookup does.
func TestListFrequentProductsSQL_OnlySellableProducts(t *testing.T) {
	for _, cond := range []string{"p.is_active = true", "p.archived = false", "p.available_in_pos = true", "p.deleted_at IS NULL"} {
		if !strings.Contains(frequentProductsSQL, cond) {
			t.Fatalf("frequent products query lacks %q", cond)
		}
	}
}

func TestListFrequentProductsSQL_DeterministicOrder(t *testing.T) {
	if !strings.Contains(frequentProductsSQL, "ORDER BY click_count DESC, id ASC") {
		t.Fatalf("frequent products query must break ties deterministically by id ASC: %s", frequentProductsSQL)
	}
}
