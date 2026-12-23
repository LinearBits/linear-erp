package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func landedCostEngine(repo *testutil.MockEntityRepository) *LandedCostEngine {
	return NewLandedCostEngine(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, &recordingLandedCostFinance{})
}

func landedCostRequest(receiptID, method string, amounts ...float64) types.AllocateLandedCostsRequest {
	req := types.AllocateLandedCostsRequest{GoodsReceiptID: receiptID, AllocationMethod: method}
	for _, a := range amounts {
		req.Costs = append(req.Costs, types.LandedCostLine{CostType: "freight", Amount: a})
	}
	return req
}

func TestLandedCostEngine_AllocateLandedCosts_ByValue(t *testing.T) {
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr1", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{
			map[string]any{"product_id": "a", "quantity": 1.0, "total": 60.0, "unit_cost": 60},
			map[string]any{"product_id": "b", "quantity": 1.0, "total": 40.0, "unit_cost": 40},
		},
	})
	e := landedCostEngine(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := e.AllocateLandedCosts(ctx, landedCostRequest("gr1", "by_value", 100))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Allocations) != 2 || out.Allocations[0].AllocatedCost+out.Allocations[1].AllocatedCost != 100 {
		t.Fatalf("%+v", out)
	}
}

func TestLandedCostEngine_AllocateLandedCosts_ByVolume(t *testing.T) {
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr2", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{
			map[string]any{"product_id": "a", "quantity": 1.0, "volume": 3.0, "total": 30.0, "unit_cost": 30},
			map[string]any{"product_id": "b", "quantity": 1.0, "volume": 1.0, "total": 70.0, "unit_cost": 70},
		},
	})
	e := landedCostEngine(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := e.AllocateLandedCosts(ctx, landedCostRequest("gr2", "by_volume", 100))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Allocations) != 2 || out.Allocations[0].AllocatedCost != 75 {
		t.Fatalf("allocations: %+v", out.Allocations)
	}
}

func TestAllocateLandedCostNeverMakesNegativeShare(t *testing.T) {
	lines := make([]landedCostLine, 100)
	for i := range lines {
		lines[i] = landedCostLine{productID: "p", quantity: 1, value: 1}
	}
	allocations, _, err := allocateLandedCost(lines, "by_quantity", 0.51, 2)
	if err != nil {
		t.Fatal(err)
	}
	var cents int
	for _, allocation := range allocations {
		share := int(math.Round(allocation.AllocatedCost * 100))
		if share < 0 || share > 1 {
			t.Fatalf("invalid share: %v", allocation.AllocatedCost)
		}
		cents += share
	}
	if cents != 51 {
		t.Fatalf("allocated %d cents, want 51", cents)
	}
}

func TestAllocateLandedCostKeepsDistinctPairsAndStableCostUpdateOrder(t *testing.T) {
	lines := []landedCostLine{
		{productID: "p|v", variantID: "x", quantity: 1, value: 1},
		{productID: "p", variantID: "v|x", quantity: 1, value: 1},
		{productID: "a", quantity: 1, value: 1},
		{productID: "p", variantID: "v|x", quantity: 1, value: 1},
	}
	allocations, costs, err := allocateLandedCost(lines, "by_value", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(allocations) != 4 || allocations[0].ProductID != "p|v" {
		t.Fatalf("receipt allocations changed order: %+v", allocations)
	}
	if len(costs) != 3 || costs[0].productID != "a" || costs[1].productID != "p" || costs[1].variantID != "v|x" || costs[1].allocated != 2 || costs[1].quantity != 2 || costs[2].productID != "p|v" || costs[2].variantID != "x" || costs[2].allocated != 1 {
		t.Fatalf("grouped costs or update order = %+v", costs)
	}
}

func TestLandedCostEngineRejectsMalformedReceiptItems(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		items  []any
	}{
		{"quantity", "by_quantity", []any{map[string]any{"product_id": "a", "quantity": "invalid", "unit_cost": 30}, map[string]any{"product_id": "b", "quantity": 1, "unit_cost": 40}}},
		{"item shape", "by_quantity", []any{map[string]any{"product_id": "a", "quantity": 1, "unit_cost": 30}, "invalid"}},
		{"weight", "by_weight", []any{map[string]any{"product_id": "a", "quantity": 1, "unit_cost": 30, "weight": "invalid"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := companyRepo()
			seedLandedCostReceipt(repo)
			if _, err := repo.Update(landedCostCtx(), "GoodsReceipt", "gr9", map[string]any{"items": tc.items}); err != nil {
				t.Fatal(err)
			}
			if _, err := landedCostEngine(repo).AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr9", tc.method, 10)); err == nil {
				t.Fatal("allocated freight from malformed receipt items")
			}
		})
	}
}

func TestLandedCostEngine_AllocateLandedCosts_MissingInputs(t *testing.T) {
	e := landedCostEngine(companyRepo())
	if _, err := e.AllocateLandedCosts(landedCostCtx(), types.AllocateLandedCostsRequest{}); err == nil {
		t.Fatal("expected error")
	}
	// A receipt that was never received has no stock to capitalise into.
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr-draft", "tenant_id": "t1", "company_id": "c1", "status": "draft",
		"items": []any{map[string]any{"product_id": "a", "quantity": 1.0, "unit_cost": 10.0}},
	})
	if _, err := landedCostEngine(repo).AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr-draft", "", 5)); err == nil {
		t.Fatal("a draft receipt must be refused")
	}
}

func landedCostCtx() context.Context {
	return tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
}

func seedLandedCostReceipt(repo *testutil.MockEntityRepository) {
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr9", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{
			map[string]any{"product_id": "a", "quantity": 2.0, "unit_cost": 30.0},
			map[string]any{"product_id": "a", "quantity": 2.0, "unit_cost": 30.0},
			map[string]any{"product_id": "b", "quantity": 1.0, "unit_cost": 40.0},
		},
	})
	repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 30.0})
	repo.Seed("Product", map[string]any{"id": "b", "tenant_id": "t1", "company_id": "c1", "cost_price": 40.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-a", "tenant_id": "t1", "company_id": "c1", "product_id": "a", "warehouse_id": "w1", "quantity_on_hand": 4.0,
	})
}

func TestLandedCostEngine_CapitalisesIntoOnHandOncePerReceipt(t *testing.T) {
	repo := companyRepo()
	seedLandedCostReceipt(repo)
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-variant-a", "tenant_id": "t1", "company_id": "c1", "product_id": "a",
		"product_variant_id": "variant-a", "warehouse_id": "w1", "quantity_on_hand": 11.0,
	})
	e := landedCostEngine(repo)
	out, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr9", "", 100))
	if err != nil {
		t.Fatal(err)
	}
	// by_value: a lines 60+60, b 40 → 37.5 + 37.5 + 25.
	var sum float64
	for _, a := range out.Allocations {
		sum += a.AllocatedCost
	}
	if sum != 100 {
		t.Fatalf("allocations sum %v, want 100", sum)
	}
	// Both base product lines aggregate: 75 over 4 base units → 30 + 18.75.
	a, _ := repo.Get(context.Background(), "Product", "a")
	if got := conv.ToFloat64(a["cost_price"]); got != 48.75 {
		t.Fatalf("product a cost = %v, want 48.75", got)
	}
	// Nothing of b is on hand: its cost is not changed.
	b, _ := repo.Get(context.Background(), "Product", "b")
	if got := conv.ToFloat64(b["cost_price"]); got != 40 {
		t.Fatalf("product b cost = %v, want 40", got)
	}

	if _, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr9", "", 100)); err == nil {
		t.Fatal("second allocation for the same receipt must be rejected")
	}
	a, _ = repo.Get(context.Background(), "Product", "a")
	if got := conv.ToFloat64(a["cost_price"]); got != 48.75 {
		t.Fatalf("product a cost after rejected retry = %v, want 48.75", got)
	}
}

func TestLandedCostEngine_RejectsBadAmountsAndMissingBasis(t *testing.T) {
	repo := companyRepo()
	seedLandedCostReceipt(repo)
	e := landedCostEngine(repo)
	for name, req := range map[string]types.AllocateLandedCostsRequest{
		"negative":        landedCostRequest("gr9", "", -5),
		"zero":            landedCostRequest("gr9", "", 0),
		"subcent costs":   landedCostRequest("gr9", "", 0.004, 0.004, 0.004),
		"column overflow": landedCostRequest("gr9", "", 1e10),
		"sum overflow":    landedCostRequest("gr9", "", math.MaxFloat64, math.MaxFloat64),
		"no weights":      landedCostRequest("gr9", "by_weight", 10),
		"unknown method":  landedCostRequest("gr9", "by_magic", 10),
	} {
		if _, err := e.AllocateLandedCosts(landedCostCtx(), req); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
	a, _ := repo.Get(context.Background(), "Product", "a")
	if got := conv.ToFloat64(a["cost_price"]); got != 30 {
		t.Fatalf("rejected allocations changed cost to %v", got)
	}
}

type recordingLandedCostFinance struct {
	plugincaps.FinancePostPort
	entries []plugincaps.JournalEntryRequest
}

func (r *recordingLandedCostFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	r.entries = append(r.entries, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je1"}, nil
}

func (r *recordingLandedCostFinance) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// The capitalised part goes to inventory, the share of goods no longer on hand
// to COGS, both against landed-cost clearing (which the carrier's bill clears),
// once per receipt.
func TestLandedCostEngine_PostsClearingJournal(t *testing.T) {
	repo := companyRepo()
	seedLandedCostReceipt(repo)
	e := landedCostEngine(repo)
	fin := &recordingLandedCostFinance{}
	e.finance = fin
	out, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr9", "", 100))
	if err != nil {
		t.Fatal(err)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("expected one journal, got %d", len(fin.entries))
	}
	je := fin.entries[0]
	if je.DedupeKey != "landed-cost:"+out.ID {
		t.Fatalf("dedupe key = %q", je.DedupeKey)
	}
	want := map[string][2]float64{"inventory": {75, 0}, "cost_of_goods_sold": {25, 0}, "landed_cost_clearing": {0, 100}}
	if len(je.Lines) != len(want) {
		t.Fatalf("lines = %+v", je.Lines)
	}
	for _, l := range je.Lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
}

func TestLandedCostEngine_PartialOnHandSplitsFreightToCOGS(t *testing.T) {
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr-partial", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{map[string]any{"product_id": "a", "quantity": 100.0, "unit_cost": 10.0}},
	})
	repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-a", "tenant_id": "t1", "company_id": "c1", "product_id": "a", "warehouse_id": "w1", "quantity_on_hand": 10.0,
	})
	fin := &recordingLandedCostFinance{}
	e := landedCostEngine(repo)
	e.finance = fin
	if _, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr-partial", "", 100)); err != nil {
		t.Fatal(err)
	}
	a, _ := repo.Get(context.Background(), "Product", "a")
	if got := conv.ToFloat64(a["cost_price"]); got != 11 {
		t.Fatalf("product a cost = %v, want 11 (10 capitalised into 10 on hand)", got)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("expected one journal, got %d", len(fin.entries))
	}
	want := map[string][2]float64{"inventory": {10, 0}, "cost_of_goods_sold": {90, 0}, "landed_cost_clearing": {0, 100}}
	for _, l := range fin.entries[0].Lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
}

func TestLandedCostEngine_DuplicateLinesUseFullReceivedQuantity(t *testing.T) {
	repo := companyRepo()
	repo.Seed("GoodsReceipt", map[string]any{
		"id": "gr-duplicate", "tenant_id": "t1", "company_id": "c1", "status": "received",
		"items": []any{
			map[string]any{"product_id": "a", "quantity": 999.0, "unit_cost": 10.0, "weight": 1.0},
			map[string]any{"product_id": "a", "quantity": 1.0, "unit_cost": 10.0, "weight": 100000.0},
		},
	})
	repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-a", "tenant_id": "t1", "company_id": "c1", "product_id": "a", "warehouse_id": "w1", "quantity_on_hand": 500.0,
	})
	fin := &recordingLandedCostFinance{}
	e := landedCostEngine(repo)
	e.finance = fin
	out, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr-duplicate", "by_weight", 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Allocations) != 2 || out.Allocations[0].AllocatedCost != 0 || out.Allocations[0].Capitalized {
		t.Fatalf("zero-share line was capitalized: %+v", out.Allocations)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("journals = %d, want one", len(fin.entries))
	}
	want := map[string][2]float64{"inventory": {0.5, 0}, "cost_of_goods_sold": {0.5, 0}, "landed_cost_clearing": {0, 1}}
	for _, line := range fin.entries[0].Lines {
		if pair, ok := want[line.AccountID]; !ok || line.Debit != pair[0] || line.Credit != pair[1] {
			t.Fatalf("journal line = %+v, want %v", line, want)
		}
		delete(want, line.AccountID)
	}
	if len(want) != 0 {
		t.Fatalf("missing journal lines: %v", want)
	}
}

func TestLandedCostEngine_BooksOnlyRepresentableCostIncrease(t *testing.T) {
	for _, tc := range []struct {
		name        string
		cost        float64
		wantUnit    float64
		wantStock   float64
		wantExpense float64
	}{
		{name: "below one cost tick", cost: 0.01, wantUnit: 10, wantExpense: 0.01},
		{name: "partial cost tick", cost: 0.15, wantUnit: 10.0001, wantStock: 0.10, wantExpense: 0.05},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := companyRepo()
			repo.Seed("GoodsReceipt", map[string]any{
				"id": "gr-precision", "tenant_id": "t1", "company_id": "c1", "status": "received",
				"items": []any{map[string]any{"product_id": "a", "quantity": 1000.0, "unit_cost": 10.0}},
			})
			repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0})
			repo.Seed("StockLevel", map[string]any{
				"id": "sl-a", "tenant_id": "t1", "company_id": "c1", "product_id": "a", "warehouse_id": "w1", "quantity_on_hand": 1000.0,
			})
			fin := &recordingLandedCostFinance{}
			e := landedCostEngine(repo)
			e.finance = fin
			out, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr-precision", "", tc.cost))
			if err != nil {
				t.Fatal(err)
			}
			product, err := repo.Get(context.Background(), "Product", "a")
			if err != nil || conv.ToFloat64(product["cost_price"]) != tc.wantUnit {
				t.Fatalf("unit cost = %v (%v), want %v", product["cost_price"], err, tc.wantUnit)
			}
			if len(out.Allocations) != 1 || out.Allocations[0].Capitalized != (tc.wantStock > 0) {
				t.Fatalf("allocation = %+v", out.Allocations)
			}
			if len(fin.entries) != 1 {
				t.Fatalf("journals = %d, want one", len(fin.entries))
			}
			got := map[string]float64{}
			for _, line := range fin.entries[0].Lines {
				got[line.AccountID] += line.Debit
				got[line.AccountID] -= line.Credit
			}
			if got["inventory"] != tc.wantStock || got["cost_of_goods_sold"] != tc.wantExpense || got["landed_cost_clearing"] != -tc.cost {
				t.Fatalf("journal = %v, want inventory %v, expense %v, clearing %v", got, tc.wantStock, tc.wantExpense, -tc.cost)
			}
		})
	}
}

// companyRepo is a mock repository with the test company (t1/c1, USD), whose
// currency every inventory value is rounded to.
func companyRepo() *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	return repo
}
