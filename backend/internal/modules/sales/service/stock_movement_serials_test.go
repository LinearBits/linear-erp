package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// recordingStock keeps the stock lines sales hands to inventory.
type recordingStock struct {
	next  plugincaps.InventoryPort
	items []plugincaps.StockItem
}

func (r *recordingStock) AtomicStockUpdate(ctx context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	r.items = append(r.items, req.Items...)
	return r.next.AtomicStockUpdate(ctx, req)
}

func recordStock(svc *DefaultService) *recordingStock {
	stock := &recordingStock{next: svc.inventoryWrite}
	svc.inventoryWrite = stock
	return stock
}

// A serial's history is read from the stock movements that name it, so the
// line a sale takes out of stock carries the serials it sold: lines of the
// same product merge into one movement that keeps every serial.
func TestProcessSale_StockLineCarriesTheSerialsSold(t *testing.T) {
	h := newSerialSaleHarness(t)
	stock := recordStock(h.svc)
	if err := h.sell("sale-1", types.ProcessSaleItem{ProductID: "p-serial", Quantity: 2, SerialNumbers: []string{"SN-1", "SN-2"}}); err != nil {
		t.Fatal(err)
	}
	if len(stock.items) != 1 || !reflect.DeepEqual(stock.items[0].SerialNumbers, []string{"SN-1", "SN-2"}) {
		t.Fatalf("sale stock lines = %+v, want one carrying SN-1 and SN-2", stock.items)
	}
	stock.items = nil
	if err := h.sell("sale-2", types.ProcessSaleItem{ProductID: "p-plain", Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	if len(stock.items) != 1 || len(stock.items[0].SerialNumbers) != 0 {
		t.Fatalf("untracked sale stock lines = %+v, want no serials", stock.items)
	}
}

func TestProcessReturn_RestockLineCarriesTheSerialsReturned(t *testing.T) {
	h := newTrackedReturnHarness(t, "track_serial_numbers", map[string]any{"serial_numbers": []any{"SN-A", "SN-B"}})
	seedSoldSerials(h, "s1", "SN-A", "SN-B")
	stock := recordStock(h.svc)
	if err := h.processTrackedReturn(t, "k1", ProcessReturnItem{SerialNumbers: []string{"SN-A"}}); err != nil {
		t.Fatal(err)
	}
	if len(stock.items) != 1 || stock.items[0].MovementType != "return_restock" ||
		!reflect.DeepEqual(stock.items[0].SerialNumbers, []string{"SN-A"}) {
		t.Fatalf("return stock lines = %+v, want one restock carrying SN-A", stock.items)
	}
}

// A void puts back what the sale's movements took out, serials included.
func TestRestoreVoidStock_CarriesTheSerialsOfTheSaleMovement(t *testing.T) {
	h := newSerialSaleHarness(t)
	stock := recordStock(h.svc)
	h.repo.Seed("StockMovement", map[string]any{
		"id": "m-sale", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "p-serial", "warehouse_id": "wh-1", "reference_type": "sale", "reference_id": "s-void",
		"movement_type": "sale", "quantity": -2.0, "unit_cost": 6.0, "serial_number": "SN-1, SN-2",
	}, map[string]any{
		"id": "m-plain", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "p-plain", "warehouse_id": "wh-1", "reference_type": "sale", "reference_id": "s-void",
		"movement_type": "sale", "quantity": -1.0, "unit_cost": 4.0,
	})
	sale := map[string]any{"id": "s-void", "sale_number": "INV-9"}
	if err := h.svc.restoreVoidStock(h.ctx, crud.NewCRUDPort(h.repo), sale, "tenant-test", "company-test", "s-void", "wrong item", time.Now()); err != nil {
		t.Fatal(err)
	}
	serials := map[string][]string{}
	for _, item := range stock.items {
		serials[item.ProductID] = item.SerialNumbers
	}
	if len(stock.items) != 2 || !reflect.DeepEqual(serials["p-serial"], []string{"SN-1", "SN-2"}) || len(serials["p-plain"]) != 0 {
		t.Fatalf("void stock lines = %+v, want p-serial carrying SN-1 and SN-2", stock.items)
	}
}
