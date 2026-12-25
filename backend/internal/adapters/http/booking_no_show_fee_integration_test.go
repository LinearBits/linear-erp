//go:build integration

package http_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// feeLine is the one line of a booking's fee invoice.
func (f *cancellationFlow) feeLine(invoiceID string) map[string]any {
	f.t.Helper()
	items, _ := f.get("Invoice", invoiceID)["items"].([]any)
	if len(items) != 1 {
		f.t.Fatalf("fee invoice %s has %d lines", invoiceID, len(items))
	}
	line, _ := items[0].(map[string]any)
	return line
}

// A company that charges for no-shows bills the fee the moment a booking is
// marked missed: one invoice, in the books, and nothing left for staff to do.
func TestBookingNoShowFee_ChargedWhenMarked(t *testing.T) {
	f := newCancellationFlow(t, "platform")
	f.setting("bookings", "no_show_fee_percent", "25")
	id := f.booking(-2 * time.Hour)

	marked := f.post("markNoShow", map[string]any{"id": id})
	if marked["status"] != "no_show" || marked["cancellation_status"] != "settled" || marked["invoice_id"] == nil {
		t.Fatalf("marked = %v", marked)
	}
	row := f.stored("marked", id, "settled", "fee_invoice")
	invoice := conv.AsString(row["invoice_id"])
	if row["status"] != "no_show" || row["no_show_at"] == nil || invoice == "" || conv.AsString(row["cancellation_document_id"]) != invoice ||
		conv.ToFloat64(row["cancellation_fee"]) != 25 || conv.ToFloat64(row["cancellation_refund_percent"]) != 75 || row["billed_at"] == nil {
		t.Fatalf("booking = %v", row)
	}
	doc := f.get("Invoice", invoice)
	if n := f.count(`invoices WHERE true`); n != 1 || conv.ToFloat64(doc["total"]) != 25 || doc["status"] != "sent" || doc["customer_id"] != f.guest {
		t.Fatalf("%d invoices; fee invoice = %v %v for %v", n, doc["status"], doc["total"], doc["customer_id"])
	}
	if line := f.feeLine(invoice); !strings.HasPrefix(conv.AsString(line["description"]), "No-show fee: Colour on ") || line["appointment_id"] != id {
		t.Fatalf("fee line = %v", line)
	}
	f.ledger("charged", map[string]float64{"1100": 25, "4000": -25})
	settled := f.post("getBookingCancellation", map[string]any{"id": id})
	if settled["no_show"] != true || settled["status"] != "settled" || settled["keep"] != 25.0 || settled["settled_number"] == "" || settled["way"] != nil {
		t.Fatalf("settled = %v", settled)
	}
	if same, err := f.settle(id, "apply", ""); err != nil || same.SettledID != invoice || f.count(`invoices WHERE true`) != 1 {
		t.Fatalf("charging it again: %v %+v, %d invoices", err, same, f.count(`invoices WHERE true`))
	}
	if _, err := f.settle(id, "forgive", "first time"); err == nil || !strings.Contains(err.Error(), "This no-show was already settled") {
		t.Fatalf("let a charged fee go: %v", err)
	}

	// Voiding the invoice opens the fee again, and staff can charge it or let it go.
	f.void(invoice)
	if row = f.stored("voided", id, "open", ""); row["invoice_id"] != nil {
		t.Fatalf("booking still on the voided invoice: %v", row["invoice_id"])
	}
	f.ledger("voided", map[string]float64{"1100": 0, "4000": 0})
	again, err := f.settle(id, "apply", "")
	f.must("charge again", err)
	if again.SettledID == "" || again.SettledID == invoice || !again.NoShow {
		t.Fatalf("charged again = %+v", again)
	}
	f.stored("charged again", id, "settled", "fee_invoice")
}

// A missed booking nobody can be billed for waits for staff: no customer, a
// customer who cannot be invoiced, or a booking that was paid before its day.
// The booking is marked all the same.
func TestBookingNoShowFee_WaitsForStaffWhenItCannotBeBilled(t *testing.T) {
	f := newCancellationFlow(t, "platform")
	f.setting("bookings", "no_show_fee_percent", "25")
	start := time.Now().UTC().Add(-2 * time.Hour)
	walkIn := func(customer any) string {
		return f.create("Appointment", map[string]any{
			"name": "Colour", "status": "confirmed", "customer_id": customer, "service_id": f.service,
			"appointment_start": start.Format(time.RFC3339), "appointment_end": start.Add(time.Hour).Format(time.RFC3339),
		})
	}

	anonymous := walkIn(nil)
	f.post("markNoShow", map[string]any{"id": anonymous})
	row := f.stored("no customer", anonymous, "open", "")
	if row["status"] != "no_show" || conv.ToFloat64(row["cancellation_fee"]) != 25 || row["invoice_id"] != nil {
		t.Fatalf("booking without a customer = %v", row)
	}
	if _, err := f.settle(anonymous, "apply", ""); err == nil || !strings.Contains(err.Error(), "customer") {
		t.Fatalf("charged nobody: %v", err)
	}
	f.set("Appointment", anonymous, map[string]any{"customer_id": f.guest})
	charged, err := f.settle(anonymous, "apply", "")
	f.must("charge once the customer is known", err)
	if line := f.feeLine(charged.SettledID); !strings.HasPrefix(conv.AsString(line["description"]), "No-show fee: ") {
		t.Fatalf("fee line = %v", line)
	}
	f.stored("charged by staff", anonymous, "settled", "fee_invoice")

	blocked := walkIn(f.create("Customer", map[string]any{"full_name": "Blocked", "status": "blocked"}))
	before := f.count(`invoices WHERE true`)
	f.post("markNoShow", map[string]any{"id": blocked})
	row = f.stored("blocked customer", blocked, "open", "")
	if row["status"] != "no_show" || row["invoice_id"] != nil || conv.ToFloat64(row["cancellation_fee"]) != 25 || f.count(`invoices WHERE true`) != before {
		t.Fatalf("booking of a blocked customer = %v, %d invoices more", row, f.count(`invoices WHERE true`)-before)
	}

	// Paid in advance: nothing is given back until staff say so.
	paid := f.booking(-2 * time.Hour)
	bill := f.bill(paid)
	f.post("markNoShow", map[string]any{"id": paid})
	row = f.stored("billed before", paid, "open", "")
	if conv.AsString(row["invoice_id"]) != bill || conv.ToFloat64(row["cancellation_refund_percent"]) != 75 {
		t.Fatalf("billed booking = %v", row)
	}
	due := f.post("getBookingCancellation", map[string]any{"id": paid})
	if due["no_show"] != true || due["way"] != "credit_note" || due["billed"] != 100.0 || due["keep"] != 25.0 || due["give_back"] != 75.0 {
		t.Fatalf("due = %v", due)
	}
	if n := f.count(`invoices WHERE invoice_type = 'credit_note'`); n != 0 {
		t.Fatalf("%d credit notes raised without staff", n)
	}
	back, err := f.settle(paid, "apply", "")
	f.must("give the rest back", err)
	if note := f.get("Invoice", back.SettledID); note["invoice_type"] != "credit_note" || conv.ToFloat64(note["total"]) != 75 {
		t.Fatalf("credit note = %v %v", note["invoice_type"], note["total"])
	}
	f.stored("given back", paid, "settled", "credit_note")
}

// closedWarehouse is inventory refusing to ship: the invoice fails after it was
// written.
type closedWarehouse struct{ inventoryservice.Service }

func (closedWarehouse) IssueInvoiceStock(context.Context, map[string]any) error {
	return errors.New("the warehouse is closed")
}

// An invoice that fails half way leaves nothing behind but the no-show: what
// the fee wrote is undone, and the fee waits for staff.
func TestBookingNoShowFee_FailedInvoiceLeavesTheNoShowMarked(t *testing.T) {
	f := newCancellationFlow(t, "platform")
	f.setting("bookings", "no_show_fee_percent", "25")
	f.deps.Registry.Register(plugincaps.CapInvoiceStock, plugincaps.InvoiceStockPort(closedWarehouse{inventoryservice.NewService(f.deps)}))
	product := f.create("Product", map[string]any{"name": "Colour", "sku": "COL-" + uuid.NewString()[:8], "price": 100, "track_inventory": false})
	f.set("BookingService", f.service, map[string]any{"product_id": product})
	if _, err := f.finance.Invoices().Create(f.scope, map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": f.guest,
		"items": []any{map[string]any{"product_id": product, "quantity": 1, "unit_price": 100}},
	}); err == nil || !strings.Contains(err.Error(), "the warehouse is closed") {
		t.Fatalf("the closed warehouse let an invoice through: %v", err)
	}

	id := f.booking(-2 * time.Hour)
	marked := f.post("markNoShow", map[string]any{"id": id})
	row := f.stored("marked", id, "open", "")
	if marked["status"] != "no_show" || row["status"] != "no_show" || row["no_show_at"] == nil || row["invoice_id"] != nil ||
		row["billed_at"] != nil || conv.ToFloat64(row["cancellation_fee"]) != 25 {
		t.Fatalf("booking = %v", row)
	}
	if n := f.count(`invoices WHERE true`); n != 0 {
		t.Fatalf("%d invoices left behind by the failed fee", n)
	}
	f.ledger("failed", map[string]float64{"1100": 0, "4000": 0})
}

// A company that set no fee marks a no-show as it always did.
func TestBookingNoShowFee_OffByDefault(t *testing.T) {
	f := newCancellationFlow(t, "platform")
	id := f.booking(-2 * time.Hour)
	f.post("markNoShow", map[string]any{"id": id})
	row := f.stored("marked", id, "", "")
	if row["status"] != "no_show" || row["cancellation_fee"] != nil || f.count(`invoices WHERE true`) != 0 {
		t.Fatalf("booking = %v, %d invoices", row, f.count(`invoices WHERE true`))
	}
	if _, err := f.settle(id, "apply", ""); err == nil || !strings.Contains(err.Error(), "Nothing is charged for this missed booking") {
		t.Fatalf("settled a no-show that owes nothing: %v", err)
	}
}

// A fee hands nothing over: the invoice for a no-show or a late cancellation
// of a service sold as a stocked, serial-tracked product is raised, and no
// unit leaves the shelf.
func TestBookingFeeInvoiceShipsNoStock(t *testing.T) {
	f := newCancellationFlow(t, "company")
	f.setting("bookings", "no_show_fee_percent", "50")
	stock := inventoryservice.NewService(f.deps)
	f.deps.Registry.Register(plugincaps.CapInvoiceStock, stock)
	f.deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(stock))
	warehouse := f.create("Warehouse", map[string]any{"name": "Salon", "code": "SALON", "is_active": true})
	kit := f.create("Product", map[string]any{"name": "Colour kit", "product_type": "standard", "track_inventory": true, "track_serial_numbers": true, "price": 100})
	f.create("SerialNumber", map[string]any{"product_id": kit, "warehouse_id": warehouse, "serial": "KIT-1", "status": "available"})
	f.set("BookingService", f.service, map[string]any{"product_id": kit})

	// Inventory is live: goods of this product ship only with their serial number.
	if _, err := f.finance.Invoices().Create(f.scope, map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": f.guest,
		"items": []any{map[string]any{"product_id": kit, "quantity": 1, "unit_price": 100}},
	}); err == nil || !strings.Contains(err.Error(), "serial number") {
		t.Fatalf("an invoice of the kit without its serial number: %v", err)
	}
	if n := f.count(`invoices WHERE true`); n != 0 {
		t.Fatalf("%d invoices before any fee", n)
	}

	missed, late := f.booking(-2*time.Hour), f.booking(3*time.Hour)
	f.post("markNoShow", map[string]any{"id": missed})
	noShow := conv.AsString(f.stored("no-show", missed, "settled", "fee_invoice")["invoice_id"])
	f.post("cancelBooking", map[string]any{"id": late})
	charged, err := f.settle(late, "apply", "")
	f.must("charge the cancellation fee", err)

	for name, want := range map[string]struct {
		invoice, label string
		total          float64
	}{"no-show": {noShow, "No-show fee: ", 50}, "cancellation": {charged.SettledID, "Cancellation fee: ", 25}} {
		doc, line := f.get("Invoice", want.invoice), f.feeLine(want.invoice)
		if conv.ToFloat64(doc["total"]) != want.total || !strings.HasPrefix(conv.AsString(line["description"]), want.label) ||
			line["product_id"] != kit || line["no_stock"] != true || line["serial_numbers"] != nil {
			t.Fatalf("%s fee invoice = %v, line %v", name, doc["total"], line)
		}
	}
	if n := f.count(`stock_movements WHERE true`); n != 0 {
		t.Fatalf("%d stock movements for two fees", n)
	}
	if n := f.count(`serial_numbers WHERE serial = 'KIT-1' AND status = 'available' AND invoice_id IS NULL`); n != 1 {
		t.Fatal("the fee sold the kit's serial number")
	}

	// The fee line never shipped, so there is nothing of it to put back on the shelf.
	_, err = f.finance.Invoices().Create(f.scope, map[string]any{
		"invoice_type": "credit_note", "status": "sent", "customer_id": f.guest, "credited_invoice_id": noShow,
		"items": []any{map[string]any{"product_id": kit, "quantity": 1, "unit_price": 50, "credited_invoice_line": 0, "restock": true}},
	})
	if err == nil {
		t.Fatal("a credit note put back goods a fee never shipped")
	}
	if n := f.count(`stock_movements WHERE true`); n != 0 {
		t.Fatalf("%d stock movements after the refused credit note", n)
	}
}
