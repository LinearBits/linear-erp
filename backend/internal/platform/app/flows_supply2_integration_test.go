//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// What happens to the stock and the purchases of a company is told to its
// workflows once, with the record as it is then, and a rule of its own can
// refuse it: then nothing of it stays. What only follows from a change that
// was let through is told, and no rule stops it.
func TestFlowsSupplyRecords(t *testing.T) {
	post := newMailbox(t)
	f := recordsFlow{newSupplyFlow(t), post}
	t.Run("stock that moves and is counted", func(t *testing.T) { f.in(t).stock() })
	t.Run("goods that arrive and go back", func(t *testing.T) { f.in(t).deliveries() })
	t.Run("batches and serial numbers", func(t *testing.T) { f.in(t).tracked() })
	t.Run("orders", func(t *testing.T) { f.in(t).orders() })
	t.Run("an order that is mailed", func(t *testing.T) { f.in(t).mailed() })
	t.Run("what was asked for", func(t *testing.T) { f.in(t).requests() })
	t.Run("products", func(t *testing.T) { f.in(t).products() })
	t.Run("a spreadsheet", func(t *testing.T) { f.in(t).imported() })
	t.Run("forecasts", func(t *testing.T) { f.in(t).forecasts() })
	t.Run("steps of a workflow", func(t *testing.T) { f.in(t).steps() })
	t.Run("a refusal names its rule", func(t *testing.T) { f.in(t).named() })
	t.Run("an order past its budget", func(t *testing.T) { f.in(t).pastBudget() })
	// The last one: the manager it takes on would have to approve the others' orders.
	t.Run("what only follows", func(t *testing.T) { f.in(t).follows() })
}

type recordsFlow struct {
	supplyFlow
	post *mailbox
}

func (f recordsFlow) in(t *testing.T) recordsFlow { return recordsFlow{f.supplyFlow.in(t), f.post} }

func (f recordsFlow) platform() platformFlow { return platformFlow{f.flowCompany} }

// change is a change of a record that a module writes itself.
type change struct {
	what string
	// key is the rule of the company that is asked, and refuses what its row
	// describes. A change nobody asks about has none.
	key  string
	when map[string]string
	make func() answer
	// record is what changes; for one that is made, id is where the answer
	// says which it is.
	entity string
	record any
	id     string
	// told is what the workflows hear of it, holds what they read there.
	told  string
	holds map[string]any
}

// judge makes a change under the rule that refuses it, which leaves nothing
// behind, and then without the rule. It returns the record.
func (f recordsFlow) judge(c change) any {
	f.t.Helper()
	if c.key != "" {
		const no = "The owner says no."
		before := f.state()
		f.platform().refuseWhen(c.key, no, c.when)
		f.refused(c.what+" the rule refuses", c.make(), c.key, no)
		for table, was := range f.state() {
			if before[table] != was {
				f.t.Fatalf("%s: refused, it still changed %s", c.what, table)
			}
		}
		f.turnOff(c.key)
	}
	var earlier []string
	if c.record != nil {
		earlier, _ = f.platform().news(c.record)
	}
	got := f.must(c.what, c.make(), http.StatusOK, http.StatusCreated)
	record := c.record
	if record == nil {
		record = got.data[c.id]
	}
	f.hears(c, record, len(earlier))
	return record
}

// hears fails unless the workflows were told of the change once, with the
// record as it is stored.
func (f recordsFlow) hears(c change, record any, earlier int) {
	f.t.Helper()
	told, payloads := f.platform().news(record)
	if len(told) != earlier+1 || told[earlier] != c.told {
		f.t.Fatalf("%s: the workflows were told %q, want one more than %d: %q", c.what, told, earlier, c.told)
	}
	payload := payloads[earlier]
	for name, want := range c.holds {
		if !same(want, payload[name]) {
			f.t.Errorf("%s: the workflows read %v as its %s, want %v", c.what, payload[name], name, want)
		}
	}
	for name, stored := range f.read(c.entity, record) {
		if value, there := payload[name]; there && !same(stored, value) {
			f.t.Errorf("%s: the workflows read %v as its %s, and it is %v", c.what, value, name, stored)
		}
	}
}

// same compares two values as they are written in JSON; an amount or a time
// may be written in two ways.
func same(a, b any) bool {
	if x, number := conv.AsFloat64(a); number {
		y, also := conv.AsFloat64(b)
		return also && x == y
	}
	if at := conv.ToTime(a); !at.IsZero() {
		// Postgres timestamptz stores microseconds; Go on Linux emits nanoseconds.
		return at.Truncate(time.Microsecond).Equal(conv.ToTime(b).Truncate(time.Microsecond))
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// state is what the company's records of supply hold, by table, and how many
// changes were told.
func (f recordsFlow) state() map[string]string {
	f.t.Helper()
	out := map[string]string{"event_outbox": fmt.Sprint(f.flowCompany.count(`event_outbox WHERE tenant_id = $1`, f.tenantID))}
	for _, table := range []string{
		"batches", "categories", "forecast_models", "forecast_predictions", "goods_receipts", "invoices", "journals", "landed_costs",
		"price_histories", "product_attributes", "product_components", "product_variants", "products", "purchase_order_items",
		"purchase_orders", "purchase_requests", "serial_numbers", "stock_adjustments", "stock_count_items", "stock_counts",
		"stock_levels", "stock_movements", "stock_reservations", "stock_transfer_items", "stock_transfers", "transaction_ledgers",
	} {
		out[table] = f.platform().text(`SELECT md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM `+table+` r WHERE r.tenant_id = $1`, f.tenantID)
	}
	return out
}

// calls is a call of a function that can be made again.
func (f recordsFlow) calls(function string, payload map[string]any) func() answer {
	return func() answer {
		f.t.Helper()
		return f.do(f.first, function, payload)
	}
}

func quoted(id any) string { return fmt.Sprintf("%q", fmt.Sprint(id)) }

func (f recordsFlow) stock() {
	item, branch := f.item(20, nil), f.store("Branch "+uuid.NewString()[:8])
	f.judge(change{
		what: "a transfer", key: "record.stocktransfer.create", when: map[string]string{"to_warehouse_id": quoted(branch)},
		make: f.calls("createStockTransfer", map[string]any{
			"from_warehouse_id": f.warehouse, "to_warehouse_id": branch, "items": []map[string]any{{"product_id": item, "quantity": 5}},
		}),
		entity: "StockTransfer", id: "transfer_id", told: "StockTransfer created", holds: map[string]any{"status": "draft", "from_warehouse_id": f.warehouse},
	})

	// The sheet of a count is counted, handed in, sent back, handed in again
	// and approved.
	const onCount = "record.stockcount.status"
	moves := func(to string) map[string]string {
		return map[string]string{"new_status": quoted(to), "warehouse_id": quoted(f.warehouse)}
	}
	count := f.judge(change{
		what: "a count sheet", key: "record.stockcount.create", when: map[string]string{"warehouse_id": quoted(f.warehouse), "status": `"in_progress"`},
		make:   f.calls("startStockCount", map[string]any{"warehouse_id": f.warehouse, "notes": "Before the holidays"}),
		entity: "StockCount", id: "stock_count_id", told: "StockCount created", holds: map[string]any{"notes": "Before the holidays"},
	})
	about := map[string]any{"stock_count_id": count}
	f.must("count a shelf", f.do(f.first, "saveStockCountLines", map[string]any{
		"stock_count_id": count, "lines": []map[string]any{{"product_id": item, "counted_quantity": 18}},
	}), http.StatusOK)
	handIn := change{
		what: "a count that is handed in", key: onCount, when: moves("completed"),
		make:   f.calls("completeStockCount", map[string]any{"stock_count_id": count, "blank_lines": "keep"}),
		entity: "StockCount", record: count, told: "stock_count.submitted to completed", holds: map[string]any{"variance_lines": 1},
	}
	f.judge(handIn)
	f.judge(change{
		what: "a count that is sent back", key: onCount, when: moves("in_progress"),
		make:   f.calls("reopenStockCount", about),
		entity: "StockCount", record: count, told: "StockCount status_changed to in_progress",
	})
	f.judge(handIn)
	f.judge(change{
		what: "a count that is approved", key: onCount, when: moves("approved"),
		make:   f.calls("approveStockCount", about),
		entity: "StockCount", record: count, told: "stock_count.approved to approved",
	})
	f.holds("once the count is approved", item, 18)

	// One that is counted elsewhere is recorded with its lines.
	whole := f.judge(change{
		what: "a count that is recorded", key: "record.stockcount.create", when: map[string]string{"count_type": `"spot"`},
		make: f.calls("createStockCount", map[string]any{
			"warehouse_id": f.warehouse, "count_type": "spot", "items": []map[string]any{{"product_id": item, "counted_quantity": 17}},
		}),
		entity: "StockCount", id: "stock_count_id", told: "stock_count.submitted", holds: map[string]any{"count_type": "spot", "status": "completed", "variance_lines": 1},
	})
	f.judge(change{
		what: "a count that is cancelled", key: onCount, when: moves("cancelled"),
		make:   f.calls("cancelStockCount", map[string]any{"stock_count_id": whole}),
		entity: "StockCount", record: whole, told: "StockCount status_changed to cancelled",
	})
	f.holds("once a count is cancelled", item, 18)
}

// approved is an approved order of a product from a supplier.
func (f recordsFlow) approved(supplier, product any, quantity, price float64) any {
	f.t.Helper()
	order := f.must("a purchase order", f.create(f.first, "PurchaseOrder", map[string]any{
		"supplier_id": supplier, "currency": "USD", "items": []map[string]any{{"product_id": product, "quantity": quantity, "unit_price": price}},
	}), http.StatusCreated).data["id"]
	f.must("approve it", f.act(f.flowCompany, order, "approve"), http.StatusOK)
	return order
}

func (f recordsFlow) deliveries() {
	item, supplier := f.item(0, nil), f.vendor()
	order := f.approved(supplier, item, 10, 5)
	receipt := uuid.NewString()
	receive := f.calls("receivePurchaseOrder", map[string]any{
		"purchase_order_id": order, "receipt_id": receipt, "warehouse_id": f.warehouse, "notes": "Two boxes",
		"lines": []map[string]any{{"product_id": item, "quantity": 10}},
	})
	// Goods of a supplier suspended since the order was approved can be booked
	// in: they are here. A company that wants to stop them says so.
	f.must("suspend the supplier", f.do(f.first, "suspendVendor", map[string]any{"id": supplier}), http.StatusOK)
	earlier, _ := f.platform().news(order)
	const onOrder, no = "record.purchaseorder.status", "Ask the owner about this supplier."
	before := f.state()
	f.platform().refuseWhen(onOrder, no, map[string]string{"new_status": `"received"`, "supplier.status": `"suspended"`})
	f.refused("goods of a suspended supplier", receive(), onOrder, no)
	if after := f.state(); !maps.Equal(before, after) {
		f.t.Fatalf("the refused goods left something behind: %v, before them %v", after, before)
	}
	f.turnOff(onOrder)
	f.judge(change{
		what: "a delivery", key: "record.goodsreceipt.create", when: map[string]string{"purchase_order_id": quoted(order), "warehouse_id": quoted(f.warehouse)},
		make: receive, entity: "GoodsReceipt", record: receipt, told: "goods_receipt.posted",
		holds: map[string]any{"status": "received", "notes": "Two boxes", "total": 50, "purchase_order_id": order},
	})
	f.hears(change{
		what: "the order that arrived", entity: "PurchaseOrder", told: "purchase_order.received to received", holds: map[string]any{"goods_receipt_id": receipt, "total": 50},
	}, order, len(earlier))

	// What it cost to bring them here is part of their value until it is
	// taken back.
	freight := f.judge(change{
		what: "the freight", key: "record.landedcost.create", when: map[string]string{"goods_receipt_id": quoted(receipt), "total_cost": `> 19`},
		make:   f.calls("allocateLandedCosts", map[string]any{"id": uuid.NewString(), "goods_receipt_id": receipt, "costs": []map[string]any{{"cost_type": "freight", "amount": 20}}}),
		entity: "LandedCost", id: "id", told: "LandedCost created", holds: map[string]any{"total_cost": 20, "goods_receipt_id": receipt},
	})
	f.judge(change{
		what: "the freight that is taken back", key: "record.landedcost.status", when: map[string]string{"new_status": `"reversed"`, "total_cost": `> 19`},
		make:   f.calls("reverseLandedCost", map[string]any{"id": freight, "reason": "Billed twice"}),
		entity: "LandedCost", record: freight, told: "LandedCost status_changed to reversed", holds: map[string]any{"reversal_reason": "Billed twice"},
	})

	// Goods go back and their replacement is awaited. A rule on the action
	// reads the receipt they came with.
	sendBack := f.calls("returnToSupplier", map[string]any{
		"receipt_id": receipt, "return_id": uuid.NewString(), "reason": "Rusty", "replace": true, "lines": []map[string]any{{"product_id": item, "quantity": 4}},
	})
	earlier, _ = f.platform().news(order)
	f.platform().refuseWhen(onOrder, no, map[string]string{"new_status": `"partially_received"`, "old_status": `"received"`})
	before = f.state()
	f.refused("goods an order waits for again", sendBack(), onOrder, no)
	if after := f.state(); !maps.Equal(before, after) {
		f.t.Fatalf("the refused return left something behind: %v, before it %v", after, before)
	}
	f.turnOff(onOrder)
	f.judge(change{
		what: "goods that go back", key: "action.returnToSupplier", when: map[string]string{"notes": `"Two boxes"`, "request.reason": `"Rusty"`},
		make: sendBack, entity: "GoodsReceipt", record: receipt, told: "GoodsReceipt updated", holds: map[string]any{"status": "received"},
	})
	f.hears(change{
		what: "the order that waits again", entity: "PurchaseOrder", told: "PurchaseOrder status_changed to partially_received",
	}, order, len(earlier))
	f.holds("once goods went back", item, 6)
}

func (f recordsFlow) tracked() {
	serials, batches := f.item(0, map[string]any{"track_serial_numbers": true}), f.item(0, map[string]any{"track_batches": true})
	// What arrived is here, whatever a rule thinks of its serial numbers.
	for _, key := range []string{"record.serialnumber.create", "record.batch.create"} {
		f.platform().refuseWhen(key, "Never.", map[string]string{"product_id": `!= "none"`})
	}
	receive := func(product any, tracking map[string]any) {
		f.t.Helper()
		line := map[string]any{"product_id": product, "quantity": 2, "unit_cost": 5}
		maps.Copy(line, tracking)
		f.must("goods without an order", f.do(f.first, "quickReceive", map[string]any{
			"receipt_id": uuid.NewString(), "supplier_id": f.supplier, "warehouse_id": f.warehouse, "lines": []map[string]any{line},
		}), http.StatusOK)
	}
	first, second := "SN-"+uuid.NewString()[:8], "SN-"+uuid.NewString()[:8]
	receive(serials, map[string]any{"serial_numbers": []string{first, second}})
	receive(batches, map[string]any{"batch_number": "LOT-7", "expiry_date": "2999-01-31"})
	for _, key := range []string{"record.serialnumber.create", "record.batch.create"} {
		f.turnOff(key)
	}
	unit := f.platform().text(`SELECT id FROM serial_numbers WHERE tenant_id = $1 AND serial = $2`, f.tenantID, first)
	f.hears(change{
		what: "a serial number", entity: "SerialNumber", told: "SerialNumber created", holds: map[string]any{"serial": first, "status": "available", "warehouse_id": f.warehouse},
	}, unit, 0)
	batch := f.platform().text(`SELECT id FROM batches WHERE tenant_id = $1 AND product_id = $2`, f.tenantID, batches)
	f.hears(change{
		what: "a batch", entity: "Batch", told: "Batch created", holds: map[string]any{"batch_number": "LOT-7", "quantity": 2, "status": "active"},
	}, batch, 0)

	hold := func(action, status string) change {
		return change{
			what: action + " a batch", key: "record.batch.status", when: map[string]string{"new_status": quoted(status), "batch_number": `"LOT-7"`},
			make:   f.calls("setBatchHold", map[string]any{"batch_id": batch, "action": action, "reason": "The mill called"}),
			entity: "Batch", record: batch, told: "Batch status_changed to " + status, holds: map[string]any{"quantity": 2},
		}
	}
	f.judge(hold("hold", "on_hold"))
	// A rule on the action reads the batch.
	const onHold, no = "action.setBatchHold", "Only the lab releases this lot."
	f.platform().refuseWhen(onHold, no, map[string]string{"batch_number": `"LOT-7"`, "status": `"on_hold"`, "request.action": `"release"`})
	f.refused("a release the rule refuses", hold("release", "").make(), onHold, no)
	f.turnOff(onHold)
	f.judge(hold("release", "active"))

	// A rule on a change of stock reads the product, and the unit says that it
	// was written off.
	written := f.judge(change{
		what: "a unit taken off the books", key: "action.adjustStock", when: map[string]string{"track_serial_numbers": "true", "request.reason": `"Broken"`},
		make: f.calls("adjustStock", map[string]any{
			"product_id": serials, "warehouse_id": f.warehouse, "adjustment_type": "remove", "quantity": 1, "reason": "Broken", "serial_numbers": []string{first},
		}),
		entity: "StockAdjustment", id: "id", told: "StockAdjustment created", holds: map[string]any{"status": "posted", "product_id": serials},
	})
	f.hears(change{what: "a unit that is written off", entity: "SerialNumber", told: "SerialNumber status_changed to written_off"}, unit, 1)
	if about := f.platform().text(`SELECT string_agg(payload_json->>'entity_type', ' ') FROM event_outbox WHERE event_type = 'stock.adjusted' AND entity_id = $1`, written); about != "StockAdjustment" {
		f.t.Errorf("stock.adjusted says it is about %q, want the StockAdjustment", about)
	}

	// A batch says when the last of it is gone, and that some of it is back.
	// The rule on batches is not asked: the change of stock was.
	f.platform().refuseWhen("record.batch.status", "Never.", map[string]string{"batch_number": `"LOT-7"`})
	for _, moved := range []struct {
		kind, status string
		left         int
	}{{"remove", "depleted", 0}, {"found", "active", 2}} {
		earlier, _ := f.platform().news(batch)
		f.must("a batch that is "+moved.status, f.do(f.first, "adjustStock", map[string]any{
			"product_id": batches, "warehouse_id": f.warehouse, "adjustment_type": moved.kind, "quantity": 2, "reason": "Counted again", "batch_number": "LOT-7",
		}), http.StatusOK)
		f.hears(change{
			what: "a batch that is " + moved.status, entity: "Batch", told: "Batch status_changed to " + moved.status, holds: map[string]any{"quantity": moved.left},
		}, batch, len(earlier))
	}
	f.turnOff("record.batch.status")
}

func (f recordsFlow) orders() {
	item := f.item(0, nil)
	lines := []map[string]any{{"product_id": item, "quantity": 10, "unit_price": 12}, {"product_id": item, "quantity": 1, "unit_price": 5}}
	order := f.judge(change{
		what: "an order", key: "record.purchaseorder.create", when: map[string]string{"total": `> 120`, "supplier_id": quoted(f.supplier)},
		make: func() answer {
			return f.create(f.first, "PurchaseOrder", map[string]any{"supplier_id": f.supplier, "currency": "USD", "items": lines})
		},
		entity: "PurchaseOrder", id: "id", told: "order.created", holds: map[string]any{"total": 125, "status": "draft"},
	})
	line := f.platform().text(`SELECT id FROM purchase_order_items WHERE purchase_order_id = $1 AND quantity = 1`, order)
	f.judge(change{
		what:   "a line of an order",
		make:   func() answer { return f.edit(f.first, "PurchaseOrderItem", line, map[string]any{"quantity": 3}) },
		entity: "PurchaseOrder", record: order, told: "PurchaseOrder updated", holds: map[string]any{"total": 135},
	})
	f.exec(`UPDATE purchase_orders SET status = 'submitted' WHERE id = $1`, order)
	f.judge(change{
		what: "an order that is rejected", key: "record.purchaseorder.status", when: map[string]string{"new_status": `"rejected"`, "rejection_reason": `"Too dear"`},
		make:   f.calls("approvePurchaseOrder", map[string]any{"purchase_order_id": order, "action": "reject", "comments": "Too dear"}),
		entity: "PurchaseOrder", record: order, told: "purchase_order.rejected to rejected", holds: map[string]any{"rejection_reason": "Too dear"},
	})

	// What is low is ordered from each supplier; one the rule refuses does not
	// keep the others from being drafted.
	allowed, refused := f.vendor(), f.vendor()
	for _, supplier := range []any{allowed, refused} {
		f.item(1, map[string]any{"supplier_id": supplier, "reorder_level": 10, "reorder_quantity": 20})
	}
	const onOrder = "record.purchaseorder.create"
	f.platform().refuseWhen(onOrder, "Not from this mill.", map[string]string{"supplier_id": quoted(refused)})
	drafted := f.must("draft what is low", f.do(f.first, "draftReorderOrders", map[string]any{"request_id": uuid.NewString()}), http.StatusOK)
	f.turnOff(onOrder)
	from := func(supplier any) int {
		return f.flowCompany.count(`purchase_orders WHERE tenant_id = $1 AND supplier_id = $2`, f.tenantID, supplier)
	}
	if from(allowed) != 1 || from(refused) != 0 || !strings.Contains(drafted.body, "Not from this mill.") {
		f.t.Fatalf("%d orders from the allowed supplier and %d from the refused one\n%s", from(allowed), from(refused), drafted.body)
	}
}

func (f recordsFlow) mailed() {
	mill := uuid.NewString()[:8] + "@mill.test"
	supplier := f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Mill " + mill, "currency": "USD", "email": mill}), http.StatusCreated).data["id"]
	order := f.approved(supplier, f.item(0, nil), 2, 40)
	mail := change{
		what: "an order that is mailed", key: "record.purchaseorder.status", when: map[string]string{"new_status": `"sent"`, "total": `> 79`},
		make:   f.calls("emailPurchaseOrder", map[string]any{"purchase_order_id": order}),
		entity: "PurchaseOrder", record: order, told: "purchase_order.sent to sent",
	}
	// Turned away by the mail server, it was not sent.
	f.post.closed.Store(true)
	if got := mail.make(); got.status < 400 {
		f.t.Fatalf("a mail that was turned away: %d %s", got.status, got.body)
	}
	f.post.closed.Store(false)
	f.is("an order whose mail was turned away", "PurchaseOrder", order, "approved")

	f.platform().refuseWhen(mail.key, "Not this week.", mail.when)
	f.refused("a mail the rule refuses", mail.make(), mail.key, "Not this week.")
	f.turnOff(mail.key)
	if n := f.post.to(mill); n != 0 {
		f.t.Fatalf("%d mails left for an order that may not go out", n)
	}
	f.judge(mail)
	if n := f.post.to(mill); n != 1 {
		f.t.Fatalf("%d mails left, want one", n)
	}
}

func (f recordsFlow) requests() {
	item := f.item(0, nil)
	ask := func() any {
		f.t.Helper()
		return f.must("a purchase request", f.create(f.first, "PurchaseRequest", map[string]any{
			"warehouse_id": f.warehouse, "notes": "For the new shelf", "items": []map[string]any{{"product_id": item, "quantity": 3}, {"product_id": item, "quantity": 4}},
		}), http.StatusCreated).data["id"]
	}
	declined := ask()
	f.judge(change{
		what: "a request that is declined", key: "record.purchaserequest.status", when: map[string]string{"new_status": `"declined"`},
		make:   f.calls("decidePurchaseRequest", map[string]any{"purchase_request_id": declined, "action": "decline", "reason": "We have enough"}),
		entity: "PurchaseRequest", record: declined, told: "PurchaseRequest status_changed to declined",
	})
	partly := ask()
	f.judge(change{
		what: "a request that is partly ordered", key: "action.orderPurchaseRequest", when: map[string]string{"notes": `"For the new shelf"`},
		make:   f.calls("orderPurchaseRequest", map[string]any{"purchase_request_id": partly, "lines": []map[string]any{{"line": 0, "supplier_id": f.supplier}}}),
		entity: "PurchaseRequest", record: partly, told: "PurchaseRequest updated", holds: map[string]any{"status": "submitted"},
	})
}

func (f recordsFlow) products() {
	part, whole := f.item(0, nil), f.item(0, nil)
	f.judge(change{
		what: "the parts of a product",
		make: f.calls("setProductComponents", map[string]any{
			"product_id": whole, "components": []map[string]any{{"product_id": part, "quantity": 4}},
		}),
		entity: "Product", record: whole, told: "product.updated",
	})

	sister, moved := uuid.NewString(), f.item(0, nil)
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Sister', 'USD')`, sister, f.tenantID)
	name := f.read("Product", moved)["name"]
	variant := f.must("a variant", f.create(f.first, "ProductVariant", map[string]any{
		"product_id": moved, "name": "Long", "sku": "LONG-" + uuid.NewString()[:8], "price": 9,
	}), http.StatusCreated).data["id"]
	const onProduct, no = "record.product.update", "This one stays with us."
	f.platform().refuseWhen(onProduct, no, map[string]string{"name": quoted(name), "changed_fields": `contains($, "company_id")`})
	move := f.calls("bulkUpdateProducts", map[string]any{"ids": []any{moved}, "updates": map[string]any{"company_id": sister, "price": 11, "tax_category": "Hardware"}})
	before := f.state()
	if got := f.must("a move the rule refuses", move(), http.StatusOK); !strings.Contains(got.body, no) {
		f.t.Fatalf("a move the rule refuses: %s", got.body)
	}
	if after := f.state(); !maps.Equal(before, after) {
		f.t.Fatalf("the refused move left something behind: %v, before it %v", after, before)
	}
	f.turnOff(onProduct)
	earlier, _ := f.platform().news(moved)
	f.must("move it", move(), http.StatusOK)
	told, payloads := f.platform().news(moved)
	if !slices.Equal(told, append(earlier, "product.updated")) {
		f.t.Fatalf("a product that moves is told as %q", told)
	}
	if last := payloads[len(payloads)-1]; last["company_id"] != sister || !same(11, last["price"]) || last["tax_category"] != "Hardware" {
		f.t.Fatalf("a product that moves is told as %v", last)
	}
	f.platform().heard("the variant that moves with it", variant, "ProductVariant created", "ProductVariant updated")
}

func (f recordsFlow) imported() {
	const onProduct, onCategory, no = "record.product.create", "record.category.create", "Spreadsheets only change what we sell."
	code := "NEW-" + uuid.NewString()[:8]
	row := map[string]any{"sku": code, "name": "Nut " + code, "price": 2, "tax_category": "Hardware", "tax_rate": 7.5}
	load := func(row map[string]any) map[string]any {
		f.t.Helper()
		rows, _ := f.must("load a spreadsheet", f.do(f.first, "importProducts", map[string]any{
			"company_id": f.companyID, "mode": "upsert", "products": []map[string]any{row},
		}), http.StatusOK).data["rows"].([]any)
		if len(rows) != 1 {
			f.t.Fatalf("loaded %v", rows)
		}
		return rows[0].(map[string]any)
	}
	filed := maps.Clone(row)
	filed["category_name"] = "Shelf " + code
	for key, sheet := range map[string]map[string]any{onProduct: row, onCategory: filed} {
		before := f.state()
		f.platform().refuseWhen(key, no, map[string]string{"user.via": `"import"`})
		if got := load(sheet); !strings.Contains(fmt.Sprint(got["error"]), no) {
			f.t.Fatalf("%s: a row the rule refuses says %v", key, got)
		}
		if after := f.state(); !maps.Equal(before, after) {
			f.t.Fatalf("%s: the refused row left something behind", key)
		}
		by := map[string]func() answer{
			onProduct: func() answer {
				return f.create(f.first, "Product", map[string]any{"name": "By hand " + code, "sku": "HAND-" + code})
			},
			onCategory: func() answer { return f.create(f.first, "Category", map[string]any{"name": "By hand " + code}) },
		}
		f.must("by hand", by[key](), http.StatusCreated)
		f.turnOff(key)
	}
	product := load(row)["product_id"]
	f.hears(change{
		what: "a product of a spreadsheet", entity: "Product", told: "product.created", holds: map[string]any{"tax_category": "Hardware", "tax_rate": 7.5},
	}, product, 0)
}

func (f recordsFlow) forecasts() {
	item := f.item(0, nil)
	model := f.must("a forecast", f.create(f.first, "ForecastModel", map[string]any{
		"name": "Forecast " + uuid.NewString()[:8], "product_id": item, "model_type": "moving_average",
		"period": "month", "history_periods": 3, "horizon_periods": 3, "smoothing_window": 3,
	}), http.StatusCreated).data["id"]
	const onModel = "record.forecastmodel.status"
	train := change{
		what: "a forecast that is trained", key: onModel, when: map[string]string{"new_status": `"trained"`, "product_id": quoted(item)},
		make:   f.calls("trainForecastModel", map[string]any{"id": model}),
		entity: "ForecastModel", record: model, told: "ForecastModel status_changed to trained",
	}
	f.judge(train)
	train.what, train.key, train.told = "a forecast that is trained again", "", "ForecastModel updated"
	f.judge(train)
	f.judge(change{
		what: "a forecast that is published", key: onModel, when: map[string]string{"new_status": `"published"`},
		make:   f.calls("publishForecast", map[string]any{"id": model}),
		entity: "ForecastModel", record: model, told: "ForecastModel status_changed to published",
	})
}

// follows is what comes with a change that was let through, or with time: it is
// told, and the rule that refuses it when somebody asks for it does not stop it.
func (f recordsFlow) follows() {
	const no = "The owner says no."
	reads := map[string]string{
		"record.stockreservation.status": "product_id", "record.productvariant.delete": "product_id", "record.stockadjustment.status": "warehouse_id",
	}
	for key, field := range reads {
		f.platform().refuseWhen(key, no, map[string]string{field: `!= "none"`})
	}
	// told is what the workflows heard of the record that a query finds, once it
	// is in that status.
	told := func(what, table, where string, key any, status string, want ...string) {
		f.t.Helper()
		read := func(column string) string {
			return f.platform().text(`SELECT COALESCE(MAX(`+column+`::text), '') FROM `+table+` WHERE tenant_id = $1 AND `+where+` = $2`, f.tenantID, key)
		}
		f.soon(what+" is "+status, func() bool { return read("status") == status })
		if payload := f.platform().heard(what, read("id"), want...); payload["status"] != status {
			f.t.Errorf("%s: the workflows read %v as its status, want %s", what, payload["status"], status)
		}
	}

	// A sale uses up what its till held.
	selling := sellingFlow{flowCompany: f.flowCompany, warehouse: fmt.Sprint(f.warehouse), tills: map[string]openTill{}}
	till := selling.open(f.flowCompany)
	selling.tills[f.userID] = till
	hold := func(product any, by string) map[string]any {
		held := map[string]any{"product_id": product, "warehouse_id": f.warehouse, "quantity": 2, "session_id": by, "reason": "In the cart"}
		f.must("hold two", f.do(f.first, "reserveStock", held), http.StatusOK)
		return held
	}
	kept, passed := f.item(5, nil), f.item(5, nil)
	held := hold(kept, till.session)
	f.refused("free the hold", f.do(f.first, "releaseStockReservation", held), "record.stockreservation.status", no)
	f.must("sell them", selling.ring(f.flowCompany, map[string]any{
		"items": []any{map[string]any{"product_id": kept, "quantity": 2, "unit_price": 9}}, "subtotal": 18, "total": 18, "amount_received": 18,
	}), http.StatusOK)
	told("a hold that is used up", "stock_reservations", "product_id", kept, "fulfilled", "StockReservation created", "StockReservation status_changed to fulfilled")

	hold(passed, uuid.NewString())
	f.exec(`UPDATE stock_reservations SET expires_at = now() - interval '1 minute' WHERE tenant_id = $1 AND product_id = $2`, f.tenantID, passed)
	f.platform().runJobs("inventory")
	told("a hold whose time is up", "stock_reservations", "product_id", passed, "expired", "StockReservation created", "StockReservation status_changed to expired")

	// The goods that a return scrapped come back with the void of its credit note.
	lines := []any{map[string]any{"product_id": f.item(5, nil), "quantity": 2, "unit_price": 9}}
	order := f.must("an order", f.create(f.first, "SalesOrder", map[string]any{"customer_id": selling.buyer(nil), "items": lines, "warehouse_id": f.warehouse}), http.StatusCreated).data["id"]
	f.must("confirm it", f.edit(f.first, "SalesOrder", order, map[string]any{"status": "confirmed"}), http.StatusOK)
	invoice := f.must("invoice it", f.do(f.first, "invoiceSalesOrder", map[string]any{"sales_order_id": order}), http.StatusOK).data["invoice_id"]
	request := f.must("ask to return them", f.do(f.first, "createRmaFromDocument", map[string]any{
		"invoice_id": invoice, "reason": "Came broken", "lines": []any{map[string]any{"line": 0, "quantity": 2}},
	}), http.StatusOK).data["id"]
	f.must("hand it in", f.do(f.first, "submitRmaRequest", map[string]any{"id": request}), http.StatusOK)
	f.must("approve it", f.as("manager").do(f.first, "approveRmaRequest", map[string]any{"id": request}), http.StatusOK)
	f.must("they arrive", f.do(f.first, "receiveRmaRequest", map[string]any{"id": request, "lines": []any{map[string]any{
		"item_id": f.platform().text(`SELECT id FROM rma_items WHERE rma_request_id = $1`, request),
		"parts":   []any{map[string]any{"quantity": 2, "condition": "damaged", "disposition": "scrap"}},
	}}}), http.StatusOK)
	settled, _ := f.must("credit them", f.do(f.first, "settleRmaRequest", map[string]any{"id": request, "outcome": "credit_note"}), http.StatusOK).data["request"].(map[string]any)
	f.must("void the credit note", f.edit(f.first, "Invoice", settled["credit_note_id"], map[string]any{"status": "cancelled"}), http.StatusOK)
	told("what was scrapped", "stock_adjustments", "source_id", settled["credit_note_id"], "cancelled", "StockAdjustment created", "StockAdjustment status_changed to cancelled")

	// A product goes with its variants, and a further company comes with a warehouse.
	product := f.item(0, nil)
	short := f.must("a variant", f.create(f.first, "ProductVariant", map[string]any{
		"product_id": product, "name": "Short", "sku": "SHORT-" + uuid.NewString()[:8], "price": 9,
	}), http.StatusCreated).data["id"]
	remove := func(entity string, id any) answer {
		return f.ask(http.MethodDelete, f.first, fmt.Sprintf("/api/v1/entities/%s/%v", entity, id), nil)
	}
	f.refused("delete the variant", remove("ProductVariant", short), "record.productvariant.delete", no)
	f.must("delete the product", remove("Product", product), http.StatusOK, http.StatusNoContent)
	f.platform().heard("the variant of a deleted product", short, "ProductVariant created", "ProductVariant deleted")
	for key := range reads {
		f.turnOff(key)
	}
	second := f.must("a further company", f.create(f.first, "Company", map[string]any{"name": "Second shop", "currency": "USD"}), http.StatusCreated).data["id"]
	first := f.platform().text(`SELECT id FROM warehouses WHERE company_id = $1`, second)
	if payload := f.platform().heard("its warehouse", first, "Warehouse created"); payload["name"] != "Main Warehouse" || payload["company_id"] != second {
		f.t.Errorf("the workflows read the warehouse as %v", payload)
	}
}

// steps lets workflows carry out what these modules do: an approved order goes
// to its supplier by mail, and a count is sent back to who counted.
func (f recordsFlow) steps() {
	run := func(event, entity, action string) (stop func()) {
		f.t.Helper()
		input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
		path := f.automation("/workflows")
		id := fmt.Sprint(f.must("save a workflow", f.ask(http.MethodPost, f.first, path, map[string]any{
			"name": action + " it", "trigger": "erp_event", "enabled": true,
			"nodes": []map[string]any{
				{"id": "trigger", "name": "It happens", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", event)}},
				{"id": "act", "name": "Act on it", "type": "erp-record-action", "x": 420, "y": 160, "inputs": []map[string]any{
					input("entityType", entity), input("entityId", "{{entity.id}}"), input("action", action), input("reason", "Count the second shelf"),
				}},
			},
			"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "act"}},
		}), http.StatusCreated).data["id"])
		f.must("publish it", f.ask(http.MethodPost, f.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
		return func() {
			f.must("delete it", f.ask(http.MethodDelete, f.first, path+"/"+id, nil), http.StatusOK, http.StatusNoContent)
		}
	}
	mill := uuid.NewString()[:8] + "@mill.test"
	supplier := f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Mill " + mill, "currency": "USD", "email": mill}), http.StatusCreated).data["id"]
	stop := run("purchase_order.approved", "PurchaseOrder", "email")
	order := f.approved(supplier, f.item(0, nil), 2, 40)
	f.soon("the workflow mails the order", func() bool { return f.read("PurchaseOrder", order)["status"] == "sent" })
	if n := f.post.to(mill); n != 1 {
		f.t.Fatalf("%d mails left, want one", n)
	}
	stop()

	item := f.item(9, nil)
	stop = run("stock_count.submitted", "StockCount", "reopen")
	count := f.must("start a count", f.do(f.first, "startStockCount", map[string]any{"warehouse_id": f.warehouse}), http.StatusOK).data["stock_count_id"]
	f.must("count a shelf", f.do(f.first, "saveStockCountLines", map[string]any{
		"stock_count_id": count, "lines": []map[string]any{{"product_id": item, "counted_quantity": 9}},
	}), http.StatusOK)
	f.must("hand it in", f.do(f.first, "completeStockCount", map[string]any{"stock_count_id": count, "blank_lines": "keep"}), http.StatusOK)
	f.soon("the workflow sends the count back", func() bool {
		told, _ := f.platform().news(count)
		return slices.Contains(told, "StockCount status_changed to in_progress")
	})
	f.is("a count that was sent back", "StockCount", count, "in_progress")
	stop()
}

// named: whoever is refused by a rule the company wrote is led to that rule.
func (f recordsFlow) named() {
	item := f.item(50, nil)
	f.must("a contract", f.create(f.first, "VendorContract", map[string]any{
		"vendor_id": f.supplier, "contract_number": "C-" + uuid.NewString()[:8], "status": "active", "minimum_order_amount": 500, "currency": "USD",
	}), http.StatusCreated)
	received := f.approved(f.supplier, item, 100, 5)
	refusals := map[string]struct {
		reads  string
		cell   string
		make   func() answer
		reason string
	}{
		"inventory.adjustment_policy": {"quantity_change", `< -10`, func() answer { return f.adjust(f.clerk, "remove", item, 40, "Broken") }, "Too many at once"},
		"purchasing.po_policy":        {"contract_shortfall", `> 0`, func() answer { return f.act(f.clerk, f.order(item, 10, 45), "submit") }, "Below the contract"},
		"receiving.variance_policy": {"signed_variance_pct", `< -50`, f.calls("receivePurchaseOrder", map[string]any{
			"purchase_order_id": received, "receipt_id": uuid.NewString(), "warehouse_id": f.warehouse, "lines": []map[string]any{{"product_id": item, "quantity": 10}},
		}), "Wait for the rest"},
	}
	for key, refusal := range refusals {
		f.put(key, rule{reads: []string{refusal.reads}, answers: []string{"allowed", "reason"}, rows: [][]string{
			{refusal.cell, `false`, fmt.Sprintf("%q", refusal.reason)}, {``, `true`, `""`},
		}})
		got := refusal.make()
		if got.status != http.StatusUnprocessableEntity || got.details["rule"] != key || got.details["rule_title"] == "" || !strings.Contains(got.message, refusal.reason) {
			f.t.Errorf("%s refuses with %d %q %v", key, got.status, got.message, got.details)
		}
		f.turnOff(key)
	}
	f.must("an order that reaches the minimum", f.act(f.clerk, f.order(item, 100, 5), "submit"), http.StatusOK)
}

// pastBudget: an order that the company's rule approves by itself waits for the
// owner when its budget rule wants somebody to let it past the budget, and an
// order the owner is asked about anyway goes past it with the same decision.
func (f recordsFlow) pastBudget() {
	const orders, budgets = "purchasing.po_policy", "budgeting.overage_policy"
	stock := f.platform().text(`SELECT id FROM chart_of_accounts WHERE company_id = $1 AND account_code = '1200'`, f.companyID)
	financeFlow{flowCompany: f.flowCompany, accounts: map[string]string{"1200": stock}}.budget("1200")
	f.put(orders, rule{reads: []string{"total_amount"}, answers: []string{"allowed", "auto_approve"}, rows: [][]string{{`> 5500`, `true`, `false`}, {``, `true`, `true`}}})
	f.put(budgets, rule{reads: []string{"document_amount"}, answers: []string{"action", "reason"}, rows: [][]string{
		{`> 4000`, `"require_approval"`, `"Rana decides past the budget"`}, {``, `"allow"`, `""`},
	}})
	item := f.item(0, nil)
	small, large, asked := f.order(item, 10, 5), f.order(item, 10, 500), f.order(item, 10, 600)
	for _, order := range []any{small, large, asked} {
		f.must("submit an order", f.act(f.clerk, order, "submit"), http.StatusOK)
	}
	f.is("a small order", "PurchaseOrder", small, "approved")
	stands := func(order any, status string, decided bool) {
		f.t.Helper()
		row := f.is("an order past the budget", "PurchaseOrder", order, status)
		if strings.Contains(budgetWarnings(row), "(Rana decides past the budget)") != decided || decidedBy(row, budgets) != decided {
			f.t.Fatalf("a %s order keeps %v", status, row["raw_payload"])
		}
	}
	stands(large, "submitted", true)
	stands(asked, "submitted", false)
	for _, order := range []any{large, asked} {
		f.must("the owner lets it past", f.decide(f.flowCompany, order, "approved"), http.StatusOK)
		stands(order, "approved", true)
	}
	f.platform().heard("the order", large,
		"order.created", "purchase_order.submitted to submitted", "purchase_order.approved to approved")
	f.turnOff(orders)
	f.turnOff(budgets)
}

// mailbox is a mail server of the test's own: what the company sends arrives
// in it, or is turned away while it is closed.
type mailbox struct {
	closed atomic.Bool
	mu     sync.Mutex
	got    []string
}

func newMailbox(t *testing.T) *mailbox {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	for name, value := range map[string]string{"SMTP_HOST": "127.0.0.1", "SMTP_PORT": port, "SMTP_FROM": "shop@test.local"} {
		t.Setenv(name, value)
	}
	box := &mailbox{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go box.receive(textproto.NewConn(conn))
		}
	}()
	return box
}

func (m *mailbox) receive(sender *textproto.Conn) {
	defer sender.Close()
	say := func(line string) { _ = sender.PrintfLine("%s", line) }
	say("220 the test")
	for {
		line, err := sender.ReadLine()
		if err != nil {
			return
		}
		switch verb, _, _ := strings.Cut(strings.ToUpper(line), " "); {
		case verb == "MAIL" && m.closed.Load():
			say("550 closed")
		case verb == "DATA":
			say("354 go on")
			lines, err := sender.ReadDotLines()
			if err != nil {
				return
			}
			m.mu.Lock()
			m.got = append(m.got, strings.Join(lines, "\n"))
			m.mu.Unlock()
			say("250 kept")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 yes")
		}
	}
}

// to counts the mails that arrived for an address.
func (m *mailbox) to(address string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, mail := range m.got {
		if strings.Contains(mail, "To: "+address) || strings.Contains(mail, "To: <"+address+">") {
			n++
		}
	}
	return n
}
