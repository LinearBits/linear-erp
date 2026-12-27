package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestLandedCostLeavesOutGoodsSentBack(t *testing.T) {
	lines, err := goodsReceiptLandedCostLines(map[string]any{"items": []any{
		map[string]any{"product_id": "kept", "quantity": 10.0, "unit_cost": 6.0, "total": 60.0},
		map[string]any{"product_id": "part", "quantity": 10.0, "unit_cost": 6.0, "total": 60.0, "returned_quantity": 5.0},
		map[string]any{"product_id": "gone", "quantity": 3.0, "unit_cost": 6.0, "returned_quantity": 3.0},
	}})
	if err != nil || len(lines) != 2 || lines[1].quantity != 5 || lines[1].value != 30 {
		t.Fatalf("lines = %+v (%v)", lines, err)
	}
	allocations, perProduct, err := allocateLandedCost(lines, "by_value", 90, 2)
	if err != nil || allocations[0].AllocatedCost != 60 || allocations[1].AllocatedCost != 30 || perProduct[1].quantity != 5 {
		t.Fatalf("allocations = %+v, %+v (%v)", allocations, perProduct, err)
	}
}

// Every issue takes its fraction of the value on hand, a return brings it
// back, and receipts and transfers leave it as it is.
func TestStockLeftSince(t *testing.T) {
	type move struct {
		kind     string
		quantity float64
	}
	for name, tc := range map[string]struct {
		onHand     float64
		moves      []move
		left, then float64
	}{
		"nothing moved":                 {100, nil, 1, 100},
		"part was sold":                 {40, []move{{"sale", -60}}, 0.4, 100},
		"sold and restocked":            {140, []move{{"sale", -60}, {"goods_receipt", 100}}, 0.4, 100},
		"restocked and sold":            {140, []move{{"goods_receipt", 100}, {"sale", -60}}, 0.7, 100},
		"a voided sale":                 {100, []move{{"sale", -60}, {"void_reversal", 60}}, 1, 100},
		"sold out, then voided":         {100, []move{{"sale", -100}, {"void_reversal", 100}}, 1, 100},
		"sold out, then part came back": {30, []move{{"sale", -100}, {"return_restock", 30}}, 0.3, 100},
		"sold out in between":           {50, []move{{"sale", -100}, {"goods_receipt", 50}}, 0, 100},
		"sold below zero, then covered": {30, []move{{"sale", -120}, {"goods_receipt", 50}}, 0, 100},
		"moved between warehouses":      {100, []move{{"transfer_out", -30}, {"transfer_in", 30}}, 1, 100},
		"used as a part, then put back": {100, []move{{"assembly_use", -60}, {"assembly_return", 60}}, 1, 100},
		"used as a part":                {40, []move{{"assembly_use", -60}}, 0.4, 100},
		"more were made":                {150, []move{{"assembly_make", 50}}, 1, 100},
		"more were made, then undone":   {80, []move{{"assembly_make", 100}, {"sale", -20}, {"assembly_unmake", -100}}, 0.9, 100},
	} {
		t.Run(name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			for i, m := range tc.moves {
				repo.Seed("StockMovement", map[string]any{"id": string(rune('a' + i)), "tenant_id": "t1", "company_id": "c1", "product_id": "p",
					"product_variant_id": nil, "movement_type": m.kind, "quantity": m.quantity, "created_at": since.Add(time.Duration(i+1) * time.Hour)})
			}
			e := NewLandedCostEngine(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil)
			scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}
			left, then, err := e.stockLeftSince(context.Background(), scope, landedCostShare{ProductID: "p"}, since, tc.onHand)
			if err != nil || roundScale4(left) != tc.left || then != tc.then {
				t.Fatalf("left %v of %v (%v), want %v of %v", left, then, err, tc.left, tc.then)
			}
		})
	}
}

func TestReverseLandedCostRefusesBadRequests(t *testing.T) {
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{"id": "gr", "tenant_id": "t1", "company_id": "c1", "status": "received", "items": []any{}})
	repo.Seed("LandedCost", map[string]any{"id": "draft", "tenant_id": "t1", "company_id": "c1", "goods_receipt_id": "gr", "status": "draft", "raw_payload": map[string]any{}})
	e := landedCostEngine(repo)
	for name, tc := range map[string]struct {
		req    types.ReverseLandedCostRequest
		status int
	}{
		"no id":           {types.ReverseLandedCostRequest{Reason: "x"}, 422},
		"no reason":       {types.ReverseLandedCostRequest{ID: "draft", Reason: "  "}, 422},
		"a long reason":   {types.ReverseLandedCostRequest{ID: "draft", Reason: strings.Repeat("x", maxLandedCostText+1)}, 422},
		"an unknown id":   {types.ReverseLandedCostRequest{ID: "none", Reason: "x"}, 404},
		"never allocated": {types.ReverseLandedCostRequest{ID: "draft", Reason: "x"}, 422},
	} {
		if _, err := e.ReverseLandedCost(landedCostCtx(), tc.req); apperr.HTTPStatus(err) != tc.status {
			t.Fatalf("%s = %v, want %d", name, err, tc.status)
		}
	}
}

func TestReverseLandedCost_AfterStockAdjustmentRoundsUnitCostCleanly(t *testing.T) {
	repo := companyRepo()
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr1", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{map[string]any{"product_id": "a", "quantity": 3.0, "unit_cost": 10.0}},
	})
	// $10 landed cost on 3 units: +3.3333/unit -> capitalised 9.9999, unit cost 13.3333.
	// A subsequent +1 stock adjustment brings on_hand to 4 (9.9999 / 4 = 2.499975 -> rounds to 2.5000).
	repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 13.3333})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "t1", "company_id": "c1", "product_id": "a", "warehouse_id": "w1", "quantity_on_hand": 4.0,
	})
	repo.Seed("StockMovement", map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "product_id": "a",
		"product_variant_id": nil, "movement_type": "adjustment", "quantity": 1.0, "created_at": since.Add(time.Minute),
	})
	repo.Seed("LandedCost", map[string]any{
		"id": "lc1", "tenant_id": "t1", "company_id": "c1", "goods_receipt_id": "gr1",
		"status": landedCostAllocated, "total_cost": 10.0, "created_at": since,
		"raw_payload": map[string]any{
			"method": "by_value",
			"shares": []any{map[string]any{"product_id": "a", "quantity": 3.0, "allocated": 10.0, "capitalised": 9.9999}},
		},
	})
	e := landedCostEngine(repo)
	e.finance = &recordingLandedCostFinance{}
	out, err := e.ReverseLandedCost(landedCostCtx(), types.ReverseLandedCostRequest{ID: "lc1", Reason: "wrong bill"})
	if err != nil {
		t.Fatal(err)
	}
	product, err := repo.Get(context.Background(), "Product", "a")
	if err != nil {
		t.Fatal(err)
	}
	if got := product["cost_price"]; got != 10.8333 {
		t.Fatalf("cost_price after reversal = %v, want 10.8333", got)
	}
	if out.FromStock != 10.0 {
		t.Fatalf("FromStock = %v, want 10", out.FromStock)
	}
}
