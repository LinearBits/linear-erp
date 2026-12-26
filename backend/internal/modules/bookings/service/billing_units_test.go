package service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// unitPicker is inventory choosing the units of a tracked product.
type unitPicker struct {
	asked []plugincaps.UnitPickRequest
	err   error
}

func (*unitPicker) AtomicStockUpdate(context.Context, plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	return plugincaps.StockUpdateResult{}, nil
}

func (p *unitPicker) PickUnits(_ context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	p.asked = append(p.asked, req)
	if p.err != nil {
		return plugincaps.UnitPick{}, p.err
	}
	out := req.Named
	if out.WarehouseID == "" {
		out.WarehouseID = "wh-main"
	}
	if len(out.SerialNumbers) == 0 {
		out.SerialNumbers = []string{"SN-OLDEST"}
	}
	return out, nil
}

func pickingFixture(t *testing.T) (*Service, *bookingInvoices, *unitPicker, func(id string) map[string]any) {
	t.Helper()
	svc, repo, invoices := bookingFixture(t)
	picker := &unitPicker{}
	svc.deps.Registry.Register(plugincaps.CapInventoryStock, plugincaps.InventoryPort(picker))
	return svc, invoices, picker, func(id string) map[string]any { return appointment(t, repo, id) }
}

func invoicedLine(invoices *bookingInvoices) map[string]any {
	return invoices.got["items"].([]any)[0].(map[string]any)
}

// A booking whose service is sold as a tracked product is invoiced with the
// units inventory chose, from the warehouse it chose.
func TestCompleteBookingNamesTheUnitsItShips(t *testing.T) {
	svc, invoices, picker, stored := pickingFixture(t)
	if err := svc.CompleteBooking(txContext(), stored("ap-1")); err != nil {
		t.Fatal(err)
	}
	want := plugincaps.UnitPickRequest{ProductID: "prod-cut", Quantity: 1}
	if len(picker.asked) != 1 || !reflect.DeepEqual(picker.asked[0], want) {
		t.Fatalf("asked %+v, want %+v", picker.asked, want)
	}
	line := invoicedLine(invoices)
	if line["warehouse_id"] != "wh-main" || !reflect.DeepEqual(line["serial_numbers"], []string{"SN-OLDEST"}) || line["no_stock"] != nil {
		t.Fatalf("line = %+v", line)
	}
}

// The units staff name when they complete or bill a booking win over the ones
// inventory would choose.
func TestCompleteBookingKeepsTheUnitsStaffNamed(t *testing.T) {
	svc, invoices, picker, stored := pickingFixture(t)
	crud.Register("Appointment", crud.NewEntityService("Appointment", "test", svc.deps))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	out, err := reg.Dispatch(txContext(), "completeBooking", json.RawMessage(`{"id":"ap-1","warehouse_id":"wh-shop","serial_numbers":["SN-7"]}`))
	if err != nil {
		t.Fatal(err)
	}
	named := plugincaps.UnitPick{WarehouseID: "wh-shop", SerialNumbers: []string{"SN-7"}}
	if len(picker.asked) != 1 || !reflect.DeepEqual(picker.asked[0].Named, named) {
		t.Fatalf("asked %+v", picker.asked)
	}
	line := invoicedLine(invoices)
	if line["warehouse_id"] != "wh-shop" || !reflect.DeepEqual(line["serial_numbers"], []string{"SN-7"}) {
		t.Fatalf("line = %+v", line)
	}
	if row := out.(map[string]any); row["status"] != "completed" || row["invoice_id"] != "inv-b" {
		t.Fatalf("booking = %+v", row)
	}

	if _, err := svc.deps.CRUD.Update(context.Background(), "Appointment", "ap-till", map[string]any{"status": "completed"}); err != nil {
		t.Fatal(err)
	}
	batches := `[{"batch_number":"B2","quantity":1}]`
	if _, err := reg.Dispatch(txContext(), "billBooking", json.RawMessage(`{"id":"ap-till","batches":`+batches+`}`)); err != nil {
		t.Fatal(err)
	}
	if got := picker.asked[1].Named.Batches; !reflect.DeepEqual(got, []plugincaps.StockBatch{{BatchNumber: "B2", Quantity: 1}}) {
		t.Fatalf("billBooking named %+v", got)
	}
	if stored("ap-till")["invoice_id"] != "inv-b" {
		t.Fatalf("booking = %+v", stored("ap-till"))
	}
}

// Too little in stock stops the completion with inventory's own words, and
// nothing is billed.
func TestCompleteBookingStopsWhenItsUnitsAreNotInStock(t *testing.T) {
	svc, invoices, picker, stored := pickingFixture(t)
	picker.err = apperr.InsufficientStock("Not enough Clippers with a serial number in stock: 1 needed, 0 there.")
	data := stored("ap-1")
	if err := svc.CompleteBooking(txContext(), data); err == nil || err.Error() != picker.err.Error() {
		t.Fatalf("completion = %v, want %v", err, picker.err)
	}
	if invoices.calls != 0 || data["invoice_id"] != nil || stored("ap-1")["status"] != "confirmed" {
		t.Fatalf("billed %d times, booking %+v", invoices.calls, stored("ap-1"))
	}
}

// A fee hands nothing over: no units are chosen for it and its line says so.
func TestFeeInvoiceShipsNothing(t *testing.T) {
	svc, invoices, picker, stored := pickingFixture(t)
	data := stored("ap-1")
	data["status"] = "cancelled"
	if err := svc.chargeFee(txContext(), data, &Cancellation{Keep: 12}); err != nil {
		t.Fatal(err)
	}
	line := invoicedLine(invoices)
	if len(picker.asked) != 0 || line["no_stock"] != true || line["product_id"] != "prod-cut" || line["unit_price"] != 12.0 ||
		line["serial_numbers"] != nil || line["warehouse_id"] != nil || line["description"] != "Cancellation fee: Haircut on 20 Dec 2026 10:00" {
		t.Fatalf("fee line = %+v, inventory asked %d times", line, len(picker.asked))
	}
}
