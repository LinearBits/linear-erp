//go:build integration

package http_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// wantAt checks what a warehouse holds of a product.
func (f *tradeFixture) wantAt(step, product, warehouse string, want float64) {
	f.t.Helper()
	var got float64
	f.must(step, f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
		WHERE product_id = $1 AND warehouse_id = $2`, product, warehouse).Scan(&got))
	if got != want {
		f.t.Fatalf("%s: the warehouse holds %v, want %v", step, got, want)
	}
}

func (f *tradeFixture) sendFrom(step, order, warehouse string, lines ...any) any {
	f.t.Helper()
	return f.run(step, "createSalesDelivery", m{"sales_order_id": order, "warehouse_id": warehouse, "dispatch_now": true, "lines": lines})["delivery_id"]
}

// One order line sent from two warehouses and credited comes back to both,
// each its own share, and a void takes each share out of where it went.
func TestCreditedGoodsGoBackToTheWarehousesTheyLeft(t *testing.T) {
	f := newTradeFixture(t, "BackWhereItLeft")
	crate := f.product("crate", 3, 10, nil)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 5, 3)
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 9, 10))
	f.sendFrom("send from the depot", order, depot, m{"line": 0, "quantity": 4})
	f.sendFrom("send from the shop", order, f.warehouse, m{"line": 0, "quantity": 2})
	// The invoice sends the last three itself, from the order's warehouse.
	invoice := f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
	holds := func(step string, shop, away float64) {
		t.Helper()
		f.wantAt(step, crate, f.warehouse, shop)
		f.wantAt(step, crate, depot, away)
	}
	credit := func(step string, quantity float64) any {
		t.Helper()
		return f.run(step, "issueCreditNote", m{"invoice_id": invoice, "reason": "came back", "lines": []any{
			m{"line": 0, "quantity": quantity, "restock": true},
		}})["credit_note_id"]
	}
	holds("invoiced", 5, 1)
	f.books("invoiced", -27, 0, 27)
	first := credit("credit six", 6)
	holds("credited six", 10, 2)
	credit("credit two", 2)
	holds("credited two more", 10, 4)
	f.books("credited eight", -3, 0, 3)
	f.voidInvoice(first)
	holds("voided the first note", 5, 3)
	credit("credit the rest", 7)
	holds("credited everything", 10, 5)
	f.books("credited everything", 0, 0, 0)
}

// A serial number and a batch go back to the warehouse each left from, whatever
// the order of the lines, and a bundle's parts with the box they left in.
func TestCreditedUnitsGoBackToTheirOwnWarehouse(t *testing.T) {
	f := newTradeFixture(t, "UnitsBackWhereTheyLeft")
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	phone := f.product("phone", 5, 0, m{"track_serial_numbers": true})
	milk := f.product("milk", 1, 0, m{"track_batches": true})
	crate := f.product("crate", 3, 4, nil)
	f.receive(crate, depot, 4, 3)
	for sn, warehouse := range map[string]string{"P1": f.warehouse, "P2": depot} {
		f.receive(phone, warehouse, 1, 5)
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": warehouse, "serial": sn, "status": "available"})
	}
	for warehouse, batches := range map[string][]plugincaps.StockBatch{
		f.warehouse: {{BatchNumber: "M1", Quantity: 4}},
		depot:       {{BatchNumber: "M1", Quantity: 1}, {BatchNumber: "M2", Quantity: 5}},
	} {
		total := 0.0
		for _, b := range batches {
			total += b.Quantity
		}
		_, err := f.inventory.AtomicStockUpdate(f.scope, inventorytypes.AtomicStockUpdateRequest{
			MovementType: "goods_receipt", ReferenceID: uuid.NewString(), Items: []inventorytypes.StockUpdateItem{{
				ProductID: milk, WarehouseID: warehouse, UnitCost: 1, QuantityChange: total, Batches: batches,
			}},
		})
		f.must("receive milk", err)
	}
	box := f.product("box", 0, 0, m{"product_type": "bundle"})
	f.madeOf(box, map[string]float64{crate: 2})
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(phone, 2, 100), orderLine(milk, 6, 2), orderLine(box, 2, 20))
	batch := func(number string, quantity float64) m {
		return m{"batch_number": number, "quantity": quantity}
	}
	f.sendFrom("send from the shop", order, f.warehouse,
		m{"line": 0, "quantity": 1, "serial_numbers": []string{"P1"}},
		m{"line": 1, "quantity": 2, "batches": []any{batch("M1", 2)}}, m{"line": 2, "quantity": 1})
	f.sendFrom("send from the depot", order, depot,
		m{"line": 0, "quantity": 1, "serial_numbers": []string{"P2"}},
		m{"line": 1, "quantity": 4, "batches": []any{batch("M1", 1), batch("M2", 3)}}, m{"line": 2, "quantity": 1})
	invoice := f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
	holds := func(step string, phones, milks, crates [2]float64) {
		t.Helper()
		for product, want := range map[string][2]float64{phone: phones, milk: milks, crate: crates} {
			f.wantAt(step, product, f.warehouse, want[0])
			f.wantAt(step, product, depot, want[1])
		}
	}
	placed := func(step, number, warehouse string, want float64) {
		t.Helper()
		var got float64
		f.must(step, f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.quantity), 0)::float8 FROM batch_stock l JOIN batches b ON b.id = l.batch_id
			WHERE b.product_id = $1 AND b.batch_number = $2 AND l.warehouse_id = $3`, milk, number, warehouse).Scan(&got))
		if got != want {
			t.Fatalf("%s: the warehouse holds %v of batch %s, want %v", step, got, number, want)
		}
	}
	holds("invoiced", [2]float64{0, 0}, [2]float64{2, 2}, [2]float64{2, 2})

	note := f.run("credit the depot's phone, some milk and both boxes", "issueCreditNote", m{"invoice_id": invoice, "reason": "came back", "lines": []any{
		m{"line": 0, "quantity": 1, "restock": true, "serial_numbers": []string{"P2"}},
		m{"line": 1, "quantity": 5, "restock": true, "batches": []any{batch("M2", 2), batch("M1", 3)}},
		m{"line": 2, "quantity": 2, "restock": true},
	}})
	holds("credited", [2]float64{0, 1}, [2]float64{4, 5}, [2]float64{4, 4})
	placed("credited", "M1", f.warehouse, 4)
	placed("credited", "M1", depot, 1)
	placed("credited", "M2", depot, 4)
	var at string
	f.must("read P2", f.db.QueryRow(f.ctx, `SELECT warehouse_id FROM serial_numbers WHERE product_id = $1 AND serial = 'P2' AND status = 'available'`, phone).Scan(&at))
	if at != depot {
		t.Fatal("P2 came back to another warehouse than it left")
	}

	f.voidInvoice(note["credit_note_id"])
	holds("voided the note", [2]float64{0, 0}, [2]float64{2, 2}, [2]float64{2, 2})
	placed("voided the note", "M1", f.warehouse, 2)
	placed("voided the note", "M2", depot, 2)
}

// Goods that left a warehouse closed since then come back to the line's own.
func TestCreditedGoodsOfAClosedWarehouse(t *testing.T) {
	f := newTradeFixture(t, "ClosedWarehouse")
	crate := f.product("crate", 3, 4, nil)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 3, 3)
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 5, 10))
	f.sendFrom("send from the shop", order, f.warehouse, m{"line": 0, "quantity": 2})
	f.sendFrom("send from the depot", order, depot, m{"line": 0, "quantity": 3})
	invoice := f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
	_, err := f.db.Exec(f.ctx, `UPDATE warehouses SET is_active = false WHERE id = $1`, depot)
	f.must("close the depot", err)
	f.run("credit all", "issueCreditNote", m{"invoice_id": invoice, "reason": "came back", "lines": []any{m{"line": 0, "quantity": 5, "restock": true}}})
	f.wantAt("credited", crate, f.warehouse, 7)
	f.wantAt("credited", crate, depot, 0)
}

// Two credit notes of one invoice at once share out what left each warehouse.
func TestTwoCreditNotesShareTheWarehouses(t *testing.T) {
	f := newTradeFixture(t, "TwoCreditNotes")
	crate := f.product("crate", 3, 3, nil)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 3, 3)
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 6, 10))
	f.sendFrom("send from the shop", order, f.warehouse, m{"line": 0, "quantity": 3})
	f.sendFrom("send from the depot", order, depot, m{"line": 0, "quantity": 3})
	invoice := f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
	var wg sync.WaitGroup
	failed := make([]string, 3)
	for i := range failed {
		wg.Go(func() {
			if code, out := f.post("issueCreditNote", m{"invoice_id": invoice, "reason": fmt.Sprint("part ", i), "lines": []any{m{"line": 0, "quantity": 2, "restock": true}}}); code != http.StatusOK {
				failed[i] = fmt.Sprint(code, out)
			}
		})
	}
	wg.Wait()
	for _, why := range failed {
		if why != "" {
			t.Fatalf("a credit note was refused: %s", why)
		}
	}
	f.wantAt("credited", crate, f.warehouse, 3)
	f.wantAt("credited", crate, depot, 3)
	f.books("credited", 0, 0, 0)
}
