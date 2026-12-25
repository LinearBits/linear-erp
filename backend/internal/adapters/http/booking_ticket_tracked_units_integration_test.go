//go:build integration

package http_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// trackedBilling is a company whose bookings and tickets are sold as tracked
// goods: a serial-tracked phone (P1 the oldest of three) and a batch-tracked
// dye (four units that expire soon, five that expire later), in one warehouse.
type trackedBilling struct {
	*cancellationFlow
	tickets          *ticketingservice.Service
	warehouse        string
	phone, dye, soap string
}

func newTrackedBilling(t *testing.T) *trackedBilling {
	t.Helper()
	f := &trackedBilling{cancellationFlow: newCancellationFlow(t, "platform")}
	stock := inventoryservice.NewService(f.deps)
	f.deps.Registry.Register(plugincaps.CapInvoiceStock, stock)
	f.deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(stock))
	f.tickets = ticketingservice.New(f.deps)
	f.deps.Registry.Register(plugincaps.CapTicketBilling, plugincaps.SourceBillingPort(f.tickets))
	f.warehouse = f.create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	f.phone = f.create("Product", map[string]any{"name": "Phone", "product_type": "standard", "track_inventory": true, "track_serial_numbers": true, "cost_price": 5})
	f.dye = f.create("Product", map[string]any{"name": "Dye", "product_type": "standard", "track_inventory": true, "track_batches": true, "cost_price": 1})
	f.soap = f.create("Product", map[string]any{"name": "Soap", "product_type": "standard", "track_inventory": true, "cost_price": 1})
	day := func(in int) string { return time.Now().UTC().AddDate(0, 0, in).Format(time.DateOnly) }
	_, err := stock.AtomicStockUpdate(f.scope, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: f.warehouse,
		Items: []inventorytypes.StockUpdateItem{
			{ProductID: f.phone, WarehouseID: f.warehouse, QuantityChange: 3},
			{ProductID: f.soap, WarehouseID: f.warehouse, QuantityChange: 3},
			{ProductID: f.dye, WarehouseID: f.warehouse, QuantityChange: 9, Batches: []plugincaps.StockBatch{
				{BatchNumber: "LATE", Quantity: 5, ExpiryDate: day(90)}, {BatchNumber: "SOON", Quantity: 4, ExpiryDate: day(10)},
			}},
		},
	})
	f.must("receive the goods", err)
	for age, serial := range []string{"P1", "P2", "P3"} {
		id := f.create("SerialNumber", map[string]any{"product_id": f.phone, "warehouse_id": f.warehouse, "serial": serial, "status": "available"})
		_, err := f.pool.Exec(context.Background(), `UPDATE serial_numbers SET created_at = now() - make_interval(days => 10 - $2) WHERE id = $1`, id, age)
		f.must("date the serial number", err)
	}
	return f
}

func (f *trackedBilling) onHand(product string) float64 {
	f.t.Helper()
	var q float64
	f.must("read stock", f.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
		WHERE tenant_id = $1::uuid AND product_id = $2`, f.tenantID, product).Scan(&q))
	return q
}

// soldOn is the serial numbers an invoice sold.
func (f *trackedBilling) soldOn(invoice string) []string {
	f.t.Helper()
	var serials []string
	f.must("read the serial numbers sold", f.pool.QueryRow(context.Background(), `SELECT COALESCE(array_agg(serial ORDER BY serial), '{}')
		FROM serial_numbers WHERE tenant_id = $1::uuid AND invoice_id = $2 AND status = 'sold'`, f.tenantID, invoice).Scan(&serials))
	return serials
}

func (f *trackedBilling) batchLeft(number string) float64 {
	f.t.Helper()
	var q float64
	f.must("read batch "+number, f.pool.QueryRow(context.Background(), `SELECT quantity::float8 FROM batches
		WHERE tenant_id = $1::uuid AND batch_number = $2`, f.tenantID, number).Scan(&q))
	return q
}

// lineSerials and lineBatches are the units an invoice line stored.
func lineSerials(line map[string]any) []string {
	var out []string
	list, _ := line["serial_numbers"].([]any)
	for _, s := range list {
		out = append(out, conv.AsString(s))
	}
	return out
}

func lineBatches(line map[string]any) map[string]float64 {
	out := map[string]float64{}
	list, _ := line["batches"].([]any)
	for _, raw := range list {
		b, _ := raw.(map[string]any)
		out[conv.AsString(b["batch_number"])] += conv.ToFloat64(b["quantity"])
	}
	return out
}

func (f *trackedBilling) soldAs(product string) {
	f.t.Helper()
	f.set("BookingService", f.service, map[string]any{"product_id": product})
}

// complete completes a booking through the API and returns its invoice.
func (f *trackedBilling) complete(body map[string]any) string {
	f.t.Helper()
	done := f.post("completeBooking", body)
	invoice := conv.AsString(done["invoice_id"])
	if done["status"] != "completed" || invoice == "" {
		f.t.Fatalf("completed = %v", done)
	}
	return invoice
}

// Completing a booking whose service is sold as a serial-tracked product bills
// it and ships the unit longest in stock, or the one staff named; with none
// left it says so and the booking stays open.
func TestCompletingABookingShipsItsSerialNumber(t *testing.T) {
	f := newTrackedBilling(t)
	f.soldAs(f.phone)

	first := f.complete(map[string]any{"id": f.booking(-time.Hour)})
	line := f.feeLine(first)
	if got := lineSerials(line); !reflect.DeepEqual(got, []string{"P1"}) || line["warehouse_id"] != f.warehouse || line["product_id"] != f.phone || line["no_stock"] != nil {
		t.Fatalf("invoice line = %v", line)
	}
	if doc := f.get("Invoice", first); doc["status"] != "sent" || conv.ToFloat64(doc["total"]) != 100 {
		t.Fatalf("invoice = %v %v", doc["status"], doc["total"])
	}
	if got := f.soldOn(first); !reflect.DeepEqual(got, []string{"P1"}) || f.onHand(f.phone) != 2 {
		t.Fatalf("sold %v, %v on hand", got, f.onHand(f.phone))
	}
	if n := f.count(`stock_movements WHERE reference_type = 'invoice' AND reference_id = $1`, first); n != 1 {
		t.Fatalf("%d stock movements for the invoice", n)
	}

	named := f.complete(map[string]any{"id": f.booking(-time.Hour), "serial_numbers": []string{"P3"}})
	if got := f.soldOn(named); !reflect.DeepEqual(got, []string{"P3"}) || !reflect.DeepEqual(lineSerials(f.feeLine(named)), []string{"P3"}) {
		t.Fatalf("named P3, sold %v on line %v", got, f.feeLine(named))
	}
	// A booking completed earlier and billed now ships a unit too.
	later := f.booking(-time.Hour)
	f.set("Appointment", later, map[string]any{"status": "completed"})
	billed := conv.AsString(f.post("billBooking", map[string]any{"id": later})["invoice_id"])
	if got := f.soldOn(billed); !reflect.DeepEqual(got, []string{"P2"}) || f.onHand(f.phone) != 0 {
		t.Fatalf("billed later: sold %v, %v on hand", got, f.onHand(f.phone))
	}

	last := f.booking(-time.Hour)
	handler := f.handler("bookings", func(reg *functions.Registry) { bookingsservice.RegisterFunctions(reg, f.bookings) })
	rec := doFunctionPostIT(t, handler, "/completeBooking", map[string]any{"id": last})
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "Not enough Phone with a serial number in stock: 1 needed, 0 there.") ||
		strings.Contains(rec.Body.String(), "choose") {
		t.Fatalf("completing with none in stock = %d %s", rec.Code, rec.Body.String())
	}
	if row := f.get("Appointment", last); row["status"] != "confirmed" || row["invoice_id"] != nil || f.count(`invoices WHERE true`) != 3 {
		t.Fatalf("booking = %v %v, %d invoices", row["status"], row["invoice_id"], f.count(`invoices WHERE true`))
	}
	rec = doFunctionPostIT(t, handler, "/completeBooking", map[string]any{"id": last, "serial_numbers": []string{"P1"}})
	if rec.Code == http.StatusOK {
		t.Fatalf("sold P1 twice: %s", rec.Body.String())
	}
}

// Completing a booking whose service is sold as a batch-tracked product ships
// the batch that expires first, or the batches staff named.
func TestCompletingABookingShipsItsBatch(t *testing.T) {
	f := newTrackedBilling(t)
	f.soldAs(f.dye)

	first := f.complete(map[string]any{"id": f.booking(-time.Hour)})
	line := f.feeLine(first)
	if got := lineBatches(line); !reflect.DeepEqual(got, map[string]float64{"SOON": 1}) || line["warehouse_id"] != f.warehouse {
		t.Fatalf("invoice line = %v", line)
	}
	if f.batchLeft("SOON") != 3 || f.batchLeft("LATE") != 5 || f.onHand(f.dye) != 8 {
		t.Fatalf("SOON %v LATE %v on hand %v", f.batchLeft("SOON"), f.batchLeft("LATE"), f.onHand(f.dye))
	}
	named := f.complete(map[string]any{"id": f.booking(-time.Hour), "batches": []map[string]any{{"batch_number": "LATE", "quantity": 1}}})
	if got := lineBatches(f.feeLine(named)); !reflect.DeepEqual(got, map[string]float64{"LATE": 1}) || f.batchLeft("LATE") != 4 || f.batchLeft("SOON") != 3 {
		t.Fatalf("named LATE: line %v, SOON %v LATE %v", got, f.batchLeft("SOON"), f.batchLeft("LATE"))
	}

	// A product nobody tracks ships as a quantity, as it always did.
	f.soldAs(f.soap)
	plain := f.complete(map[string]any{"id": f.booking(-time.Hour)})
	if line := f.feeLine(plain); line["serial_numbers"] != nil || line["batches"] != nil || f.onHand(f.soap) != 2 {
		t.Fatalf("untracked line = %v, %v on hand", line, f.onHand(f.soap))
	}
}

// The box office sells a priced ticket of a type sold as a tracked product:
// the invoice ships the oldest serial number or the batch that expires first,
// and the ticket is issued.
func TestSellingATicketShipsItsTrackedUnit(t *testing.T) {
	f := newTrackedBilling(t)
	event := f.create("Event", map[string]any{"name": "Launch", "status": "published", "capacity": 10})
	ticketType := func(name, product string) string {
		return f.create("TicketType", map[string]any{"name": name, "event_id": event, "status": "active", "price": 25, "quantity_available": 10, "product_id": product})
	}
	withPhone, withDye := ticketType("Phone bundle", f.phone), ticketType("Colour pass", f.dye)
	sell := func(req map[string]any) (string, map[string]any) {
		t.Helper()
		req["customer_id"] = f.guest
		ticket, err := f.tickets.IssueNewTicket(f.scope, req)
		f.must("sell the ticket", err)
		invoice := conv.AsString(ticket["invoice_id"])
		if invoice == "" || ticket["ticket_code"] == nil || f.count(`issued_tickets WHERE invoice_id = $1`, invoice) != 1 {
			t.Fatalf("ticket = %v", ticket)
		}
		return invoice, f.feeLine(invoice)
	}

	invoice, line := sell(map[string]any{"ticket_type_id": withPhone})
	if got := lineSerials(line); !reflect.DeepEqual(got, []string{"P1"}) || line["warehouse_id"] != f.warehouse || !reflect.DeepEqual(f.soldOn(invoice), []string{"P1"}) || f.onHand(f.phone) != 2 {
		t.Fatalf("phone ticket line = %v, sold %v, %v on hand", line, f.soldOn(invoice), f.onHand(f.phone))
	}
	invoice, _ = sell(map[string]any{"ticket_type_id": withPhone, "serial_numbers": []any{"P3"}})
	if got := f.soldOn(invoice); !reflect.DeepEqual(got, []string{"P3"}) {
		t.Fatalf("named P3, sold %v", got)
	}
	_, line = sell(map[string]any{"ticket_type_id": withDye})
	if got := lineBatches(line); !reflect.DeepEqual(got, map[string]float64{"SOON": 1}) || f.batchLeft("SOON") != 3 || f.onHand(f.dye) != 8 {
		t.Fatalf("dye ticket line = %v, SOON %v, %v on hand", line, f.batchLeft("SOON"), f.onHand(f.dye))
	}

	sell(map[string]any{"ticket_type_id": withPhone})
	tickets, invoices := f.count(`issued_tickets WHERE true`), f.count(`invoices WHERE true`)
	_, err := f.tickets.IssueNewTicket(f.scope, map[string]any{"ticket_type_id": withPhone, "customer_id": f.guest})
	if err == nil || !strings.Contains(err.Error(), "Not enough Phone with a serial number in stock: 1 needed, 0 there.") {
		t.Fatalf("selling with no phone left: %v", err)
	}
	if f.count(`issued_tickets WHERE true`) != tickets || f.count(`invoices WHERE true`) != invoices {
		t.Fatal("a ticket or an invoice was left behind by the refused sale")
	}
}
