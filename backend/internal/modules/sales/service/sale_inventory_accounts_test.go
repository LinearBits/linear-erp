package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Cost of goods sold relieves the account each product is carried in
// (products.inventory_account): finished goods, raw materials or inventory. A
// return puts the cost back on the same accounts.
func TestSaleAndReturnJournals_RelieveEachProductsInventoryAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	for id, account := range map[string]string{
		"table": plugincaps.FinishedGoodsInventoryAccount,
		"plank": plugincaps.RawMaterialsInventoryAccount,
		"mug":   plugincaps.InventoryAccount,
	} {
		mock.Seed("Product", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "inventory_account": account})
	}
	cogs := []saleCOGSLine{
		{ProductID: "table", Quantity: 1, UnitCost: 40},
		{ProductID: "plank", Quantity: 2, UnitCost: 5},
		{ProductID: "mug", Quantity: 3, UnitCost: 2},
	}
	if err := classifyInventoryAccounts(context.Background(), crud.NewCRUDPort(mock), "t1", "c1", cogs); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{
		plugincaps.FinishedGoodsInventoryAccount: 40,
		plugincaps.RawMaterialsInventoryAccount:  10,
		plugincaps.InventoryAccount:              6,
	}

	p := saleParams{InvoiceNumber: "INV-9", Total: dec(100), Tenders: []sale.Tender{{Method: "cash", Amount: dec(100)}}}
	debit, credit, got := journalTotals(saleJournalLines(p, cogs))
	if debit != credit || got[saleAcctCOGS] != 56 {
		t.Fatalf("sale journal unbalanced or COGS wrong: %v/%v %v", debit, credit, got)
	}
	for acct, v := range want {
		if math.Abs(got[acct]+v) > 0.001 {
			t.Errorf("sale %s = %v, want -%v", acct, got[acct], v)
		}
	}

	debit, credit, got = journalTotals(returnJournalLines("R-9", 2, 0, 0, []returnRefundTender{{Method: "cash", Amount: 100}}, cogs))
	if debit != credit || got[saleAcctCOGS] != -56 {
		t.Fatalf("return journal unbalanced or COGS wrong: %v/%v %v", debit, credit, got)
	}
	for acct, v := range want {
		if math.Abs(got[acct]-v) > 0.001 {
			t.Errorf("return %s = %v, want %v", acct, got[acct], v)
		}
	}
}
