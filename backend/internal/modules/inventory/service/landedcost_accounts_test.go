package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Landed cost capitalised into a raw material raises Raw Materials, the
// account the product is carried in.
func TestLandedCostEngine_CapitalisesIntoEachProductsInventoryAccount(t *testing.T) {
	repo := companyRepo()
	seedLandedCostReceipt(repo)
	repo.Seed("Product", map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "cost_price": 30.0, "inventory_account": plugincaps.RawMaterialsInventoryAccount})
	e := landedCostEngine(repo)
	fin := &recordingLandedCostFinance{}
	e.finance = fin
	if _, err := e.AllocateLandedCosts(landedCostCtx(), landedCostRequest("gr9", "", 100)); err != nil {
		t.Fatal(err)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("expected one journal, got %d", len(fin.entries))
	}
	want := map[string][2]float64{
		plugincaps.RawMaterialsInventoryAccount: {75, 0},
		"cost_of_goods_sold":                    {25, 0},
		"landed_cost_clearing":                  {0, 100},
	}
	lines := fin.entries[0].Lines
	if len(lines) != len(want) {
		t.Fatalf("lines = %+v", lines)
	}
	for _, l := range lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
}
