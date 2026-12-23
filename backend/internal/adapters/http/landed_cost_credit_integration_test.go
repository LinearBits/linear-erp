//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// A carrier's credit for freight that is already in the cost of the goods has
// nothing left to clear: it is a price difference, as a credit on the goods
// themselves is. What the bill charged and nobody added to stock yet still
// clears with the credit.
func TestSupplierCreditOnLandedCostLeavesNothingOnClearing(t *testing.T) {
	const clearing, variance = "2050", "5150"
	f := newPayablesFixture(t)
	inventory := inventoryservice.NewService(f.deps)
	carrier := f.supplier("Sea Carrier", "standard")
	warehouse := f.create("Warehouse", map[string]any{"name": "Main", "is_active": true})
	product := f.create("Product", map[string]any{"name": "Imported", "track_inventory": true, "cost_price": 10})
	f.create("StockLevel", map[string]any{"product_id": product, "warehouse_id": warehouse, "quantity_on_hand": 100})
	receipt := f.create("GoodsReceipt", map[string]any{"receipt_number": "GR-LC", "status": "received", "warehouse_id": warehouse,
		"items": []any{map[string]any{"product_id": product, "quantity": 100, "unit_cost": 10}}})
	bill := func(reference string) string {
		t.Helper()
		row, err := f.fin.Invoices().Create(f.ctx, map[string]any{
			"invoice_type": "purchase", "status": "sent", "supplier_id": carrier, "invoice_date": "2026-11-20", "supplier_invoice_ref": reference,
			"items": []any{map[string]any{"description": "Sea freight", "quantity": 1, "unit_price": 100, "landed_cost": true, "tax_rate": 0}},
		})
		f.must("bill "+reference, err)
		return crud.Stringify(row["id"])
	}
	allocate := func(reference string, amount float64) string {
		t.Helper()
		out, err := inventory.AllocateLandedCosts(f.ctx, inventorytypes.AllocateLandedCostsRequest{
			ID: uuid.NewString(), GoodsReceiptID: receipt, BillReference: reference,
			Costs: []inventorytypes.LandedCostLine{{CostType: "freight", Amount: amount}},
		})
		f.must("allocate "+reference, err)
		return out.ID
	}
	credit := func(billID string, amount float64) string {
		t.Helper()
		status, note, body := f.call("createSupplierCreditNote", map[string]any{"bill_id": billID, "reason": "Overcharged freight",
			"date": "2026-11-21", "idempotency_key": uuid.NewString(), "lines": []any{map[string]any{"line": 0, "amount": amount}}})
		if status != 200 {
			t.Fatalf("credit: %d %s", status, body)
		}
		return crud.Stringify(note["credit_note_id"])
	}

	first := bill("BL-1")
	allocate(" bl-1 ", 100)
	f.wantBalances("billed and allocated", map[string]float64{clearing: 0, variance: 0})
	note := credit(first, 20)
	f.wantBalances("credited after it was allocated", map[string]float64{clearing: 0, variance: -20})
	_, err := f.fin.Invoices().Update(f.ctx, note, map[string]any{"status": "cancelled"})
	f.must("cancel the credit", err)
	f.wantBalances("credit cancelled", map[string]float64{clearing: 0, variance: 0})

	second := bill("BL-2")
	credit(second, 20)
	f.wantBalances("credited before it was allocated", map[string]float64{clearing: 80, variance: 0})
	allocate("BL-2", 80)
	f.wantBalances("allocated for what is left", map[string]float64{clearing: 0, variance: 0})

	third := bill("BL-3")
	allocate("BL-3", 60)
	credit(third, 30)
	f.wantBalances("credited within what is not allocated", map[string]float64{clearing: 10, variance: 0})
	credit(third, 30)
	f.wantBalances("credited past what is not allocated", map[string]float64{clearing: 0, variance: -20})

	fourth := bill("BL-4")
	wrong := allocate("BL-4", 100)
	_, err = inventory.ReverseLandedCost(f.ctx, inventorytypes.ReverseLandedCostRequest{ID: wrong, Reason: "Wrong receipt"})
	f.must("reverse", err)
	credit(fourth, 100)
	f.wantBalances("a reversed landed cost does not count", map[string]float64{clearing: 0, variance: -20})
}
