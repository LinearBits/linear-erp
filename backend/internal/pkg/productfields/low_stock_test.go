package productfields

import (
	"regexp"
	"strings"
	"testing"
)

// The low-stock rule reads catalog's items from its parameter, never the
// catalog tables: inventory (supply) and products (commerce) live in different
// suites, whose tables may sit in different schemas.
func TestLowStockItemsCTEReadsItemsFromItsParameter(t *testing.T) {
	sql := LowStockItemsCTE(6, 0)
	if !strings.Contains(sql, "jsonb_to_recordset($6::jsonb)") {
		t.Fatalf("items are not read from $6:\n%s", sql)
	}
	if regexp.MustCompile(`\b(products|product_variants|categories)\b`).MatchString(sql) {
		t.Fatalf("the low-stock rule queries a catalog table:\n%s", sql)
	}
	if !strings.Contains(LowStockItemsCTE(5, 0), "$5::jsonb") || strings.Contains(LowStockItemsCTE(5, 0), "$6") {
		t.Fatal("the items parameter does not follow itemsArg")
	}
}

// Every low-stock figure counts products: low_products groups the low items
// of LowStockItemsCTE by product, one row each with its lowest item and how
// many of its items are low, and still reads only its parameter.
func TestLowStockProductsCTECountsProducts(t *testing.T) {
	sql := LowStockProductsCTE(6)
	if !strings.HasPrefix(sql, LowStockItemsCTE(6, 0)+",") {
		t.Fatalf("low_products does not extend the items rule:\n%s", sql)
	}
	for _, want := range []string{
		"low_products AS (",
		"SELECT DISTINCT ON (product_id)",
		"COUNT(*) OVER (PARTITION BY product_id) AS low_items",
		"WHERE " + LowStockItemCondition,
		"ORDER BY product_id, on_hand ASC",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("low_products lacks %q:\n%s", want, sql)
		}
	}
	if regexp.MustCompile(`\b(products|product_variants|categories)\b`).MatchString(sql) {
		t.Fatalf("the low-stock rule queries a catalog table:\n%s", sql)
	}
}
