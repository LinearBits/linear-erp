package schemasql

import "testing"

func TestColumnsReadsTheBaselineAndForwardMigrations(t *testing.T) {
	cols := Columns(t)
	if len(cols) < 100 {
		t.Fatalf("tables = %d, want the full schema", len(cols))
	}
	products := cols["products"]
	if !products["sku"] || !products["cost_price"] {
		t.Fatalf("products columns = %v", products)
	}
	if products["cost"] || products["status"] {
		t.Fatal("dropped product columns must not be listed")
	}
	if cols["deals"] != nil {
		t.Fatal("dropped tables must not be listed")
	}
}
