package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A receipt that fills oversold stock books the cost difference on the
// oversold units between the inventory account and cost of goods sold, so the
// inventory account matches the stock valuation afterwards.
func TestReceiptIntoNegativeStockBooksTheCostDifference(t *testing.T) {
	for name, tc := range map[string]struct {
		cost   float64
		debit  string
		credit string
		amount float64
	}{
		"dearer than they left at":  {cost: 14, debit: negativeStockCostAccount, credit: plugincaps.InventoryAccount, amount: 16},
		"cheaper than they left at": {cost: 8, debit: plugincaps.InventoryAccount, credit: negativeStockCostAccount, amount: 8},
	} {
		t.Run(name, func(t *testing.T) {
			repo := companyRepo()
			repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0, "product_type": "goods"})
			repo.Seed("StockLevel", map[string]any{"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-a", "quantity_on_hand": -4.0})
			svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
			ledger := &recordingLandedCostFinance{}
			svc.finance = ledger
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})

			cmd := stockMutationCommand{ProductID: "p1", WarehouseID: "w-a", Delta: 6, UnitCost: tc.cost, ReferenceType: "goods_receipt", ReferenceID: "gr-1"}
			if err := svc.applyInboundWeightedAverageCost(ctx, cmd); err != nil {
				t.Fatal(err)
			}
			rows, _, _ := repo.List(ctx, "Product", map[string]any{"id": "p1"}, 1, 0)
			if got := conv.ToFloat64(rows[0]["cost_price"]); got != tc.cost {
				t.Fatalf("cost_price = %v, want the receipt's %v", got, tc.cost)
			}
			if len(ledger.entries) != 1 {
				t.Fatalf("journals = %d, want 1", len(ledger.entries))
			}
			debits, credits := map[string]float64{}, map[string]float64{}
			for _, l := range ledger.entries[0].Lines {
				debits[l.AccountID] += l.Debit
				credits[l.AccountID] += l.Credit
			}
			if debits[tc.debit] != tc.amount || credits[tc.credit] != tc.amount {
				t.Fatalf("lines = %+v, want %v from %s to %s", ledger.entries[0].Lines, tc.amount, tc.credit, tc.debit)
			}
		})
	}
}

// A receipt into stock that is not negative books no cost difference.
func TestReceiptIntoPositiveStockBooksNoCostDifference(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0})
	repo.Seed("StockLevel", map[string]any{"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-a", "quantity_on_hand": 2.0})
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ledger := &recordingLandedCostFinance{}
	svc.finance = ledger
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p1", Delta: 2, UnitCost: 14}); err != nil {
		t.Fatal(err)
	}
	if len(ledger.entries) != 0 {
		t.Fatalf("journals = %+v, want none", ledger.entries)
	}
}
