package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestValuationProductName(t *testing.T) {
	if got := valuationProductName(map[string]any{"name": "Widget"}); got != "Widget" {
		t.Fatalf("name = %q", got)
	}
	if got := valuationProductName(map[string]any{"full_name": "Legacy Widget"}); got != "Legacy Widget" {
		t.Fatalf("legacy name = %q", got)
	}
}

func TestValuationUnitCostPrefersVariantCost(t *testing.T) {
	product := map[string]any{"cost_price": 350.0}
	if got, known := valuationUnitCost(425, product, true, map[string]any{"cost_price": 0.0}); !known || got != 0 {
		t.Fatalf("free variant cost = %v (%v), want known zero", got, known)
	}
	if _, known := valuationUnitCost(0, map[string]any{"cost_price": nil}, true, nil); known {
		t.Fatal("a product without a recorded cost must be unknown")
	}
	if got, known := valuationUnitCost(425, product, true, map[string]any{"cost_price": 500.0}); !known || got != 500 {
		t.Fatalf("variant row cost = %v (%v), want the variant's 500", got, known)
	}
	if got, known := valuationUnitCost(425, product, true, nil); !known || got != 425 {
		t.Fatalf("product row cost = %v (%v), want the engine's 425", got, known)
	}
	if got, known := valuationUnitCost(0, product, true, map[string]any{}); !known || got != 350 {
		t.Fatalf("fallback cost = %v (%v), want cost_price 350", got, known)
	}
	if _, known := valuationUnitCost(0, nil, false, nil); known {
		t.Fatal("cost of an unknown product must be unknown")
	}
}

func TestGetInventoryValuation_WeightedAverageUsesStoredWarehouseCosts(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Product",
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p1", "cost_price": 16.0})),
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p2", "cost_price": 12.0})),
	)
	// These are the engine's free, paid and unset variant fixture and its
	// transfer fixture. The lookup reports product totals including transit.
	for _, variant := range []struct {
		id       string
		cost     any
		quantity float64
	}{{"free", 0.0, 2}, {"paid", 20.0, 3}, {"unset", nil, 1}} {
		repo.seed("ProductVariant", map[string]any{
			"id": variant.id, "name": variant.id, "tenant_id": "tenant-test", "company_id": "company-test",
			"product_id": "p1", "cost_price": variant.cost,
		})
		repo.seed("StockLevel", testutil.NewStockLevel(testutil.WithFields(map[string]any{
			"id": "sl-" + variant.id, "product_id": "p1", "product_variant_id": variant.id, "quantity_on_hand": variant.quantity,
		})))
	}
	repo.seed("StockLevel", testutil.NewStockLevel(testutil.WithFields(map[string]any{
		"id": "sl-transit", "product_id": "p2", "quantity_on_hand": 4.0,
	})))
	svc := NewService(reportsTestDeps(repo)).(*DefaultReportService)
	svc.inventory = fakeInventoryValuer{
		InventoryLookupPort: plugincaps.NewCRUDInventoryLookup(repo),
		valuation: &plugincaps.InventoryValuation{
			Method: "weighted_average",
			Items: []plugincaps.InventoryValuationItem{
				{ProductID: "p1", Quantity: 6, Value: 76},
				{ProductID: "p2", Quantity: 10, Value: 108}, // 4 x 12 held, 6 x 10 in transit.
			},
		},
	}
	resp, err := svc.GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	var variants, held float64
	for _, row := range resp.Rows {
		if row.ProductID == "p2" {
			held += row.TotalValue
			continue
		}
		variants += row.TotalValue
		if row.ProductName == "free" {
			raw, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			if row.UnitCost != 0 || row.CostUnknown || !strings.Contains(string(raw), `"cost_unknown":false`) {
				t.Fatalf("free variant = %s, want a known zero cost", raw)
			}
		}
	}
	if variants != 76 || held != 48 || resp.TotalValue != 124 || resp.UnknownCostRows != 0 {
		t.Fatalf("variants = %v, warehouse = %v, valuation = %+v", variants, held, resp)
	}
}

func TestListLookupPages_RespectsContextAndSafetyCeiling(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := listLookupPages(canceledCtx, func(_ context.Context, _, _ int32) ([]map[string]any, error) {
		t.Fatal("fetch should not run on canceled context")
		return nil, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	orig := lookupMaxRows
	lookupMaxRows = int(pagination.ScanPageSize)
	t.Cleanup(func() { lookupMaxRows = orig })
	fullPage := make([]map[string]any, pagination.ScanPageSize)
	_, err := listLookupPages(context.Background(), func(_ context.Context, _, _ int32) ([]map[string]any, error) {
		return fullPage, nil
	})
	if err == nil || !strings.Contains(err.Error(), "safety row limit") {
		t.Fatalf("expected safety row limit error, got %v", err)
	}
}

func TestGetInventoryValuation_RoundsMoneyWithoutFloatDrift(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "USD"})
	repo.seed("Product",
		map[string]any{"id": "p1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Item 1", "cost_price": 0.1},
		map[string]any{"id": "p2", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Item 2", "cost_price": 0.2},
	)
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 3.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p2", "warehouse_id": "w1", "quantity_on_hand": 1.0})),
	)
	resp, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(testCtx(), types.ReportRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
	})
	if err != nil {
		t.Fatalf("GetInventoryValuation: %v", err)
	}
	if len(resp.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(resp.Rows))
	}
	for _, row := range resp.Rows {
		if row.ProductID == "p1" && row.TotalValue != 0.3 {
			t.Fatalf("p1 TotalValue = %.17f, want exact 0.3", row.TotalValue)
		}
	}
	if resp.TotalValue != 0.5 {
		t.Fatalf("TotalValue = %.17f, want exact 0.5", resp.TotalValue)
	}
}
