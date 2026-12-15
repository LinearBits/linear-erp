package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestStockCountHelpers(t *testing.T) {
	if !stockCountApprovableStatus("completed") || stockCountApprovableStatus("draft") || stockCountApprovableStatus("approved") {
		t.Fatal("unexpected approvable status")
	}
	row := map[string]any{"tenant_id": "t1", "company_id": "c1"}
	if !stockCountInScope(row, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}) {
		t.Fatal("expected in-scope stock count")
	}
	if stockCountInScope(row, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "other"}}) {
		t.Fatal("expected out-of-scope stock count")
	}
}

func TestScopedEntityFilter_IncludesTenantAndCompany(t *testing.T) {
	got := scopedEntityFilter(tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, "id-1")
	if got["id"] != "id-1" || got["tenant_id"] != "t1" || got["company_id"] != "c1" {
		t.Fatalf("filter = %#v", got)
	}
	parent := scopedParentFilter(tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, "stock_count_id", "sc-1")
	if parent["stock_count_id"] != "sc-1" || parent["tenant_id"] != "t1" || parent["company_id"] != "c1" {
		t.Fatalf("parent filter = %#v", parent)
	}
}

func TestStockCountVarianceLines_ZeroCountAndVariants(t *testing.T) {
	lines, err := stockCountVarianceLines([]map[string]any{
		// A genuine zero count is a loss of the whole expected quantity.
		{"product_id": "p1", "counted_quantity": 0.0, "expected_quantity": 5.0},
		{"product_id": "p2", "counted_quantity": 4.0, "expected_quantity": 0.0},
		{"product_id": "p4", "counted_quantity": 2.0, "expected_quantity": 2.0},
		{"product_id": "p5", "product_variant_id": "v5", "counted_quantity": 1.0, "expected_quantity": 3.0},
	}, "w1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, l := range lines {
		if l.WarehouseID != "w1" {
			t.Fatalf("warehouse = %q", l.WarehouseID)
		}
		got[l.ProductID+"|"+l.VariantID] = l.QuantityChange
	}
	want := map[string]float64{"p1|": -5, "p2|": 4, "p5|v5": -2}
	if len(got) != len(want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %v, want %v (all %v)", k, got[k], v, got)
		}
	}
}

func TestStockCountVarianceLinesRejectsDuplicateProductAndVariant(t *testing.T) {
	_, err := stockCountVarianceLines([]map[string]any{
		{"product_id": "p1", "counted_quantity": 5.0, "expected_quantity": 5.0},
		{"product_id": "p1", "counted_quantity": 3.0, "expected_quantity": 5.0},
	}, "w1")
	if err == nil {
		t.Fatal("accepted duplicate product and variant lines")
	}
}

func TestStockCountVarianceLinesRejectsInvalidStoredItems(t *testing.T) {
	for _, item := range []map[string]any{
		{"product_id": "p1", "counted_quantity": "unknown", "expected_quantity": 5.0},
		{"product_id": "p1", "counted_quantity": 1.0, "expected_quantity": "unknown"},
		{"product_id": "p1", "counted_quantity": -1.0, "expected_quantity": 5.0},
		{"counted_quantity": 1.0, "expected_quantity": 5.0},
	} {
		if _, err := stockCountVarianceLines([]map[string]any{item}, "w1"); err == nil {
			t.Errorf("invalid stored item was accepted: %v", item)
		}
	}
}
