package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// outbox keeps the events it is given.
type outbox struct{ told []events.Event }

func (o *outbox) Enqueue(_ context.Context, event events.Event) error {
	o.told = append(o.told, event)
	return nil
}

// Every document that bills a booking, gives it back or claims it again tells
// of the booking once, and one an action makes on the way to saving the
// booking leaves it to that save.
func TestADocumentTellsOfTheBookingItChanges(t *testing.T) {
	svc, repo, invoices := bookingFixture(t)
	box := &outbox{}
	svc.deps.Outbox = box
	crud.Register(entityAppointment, crud.NewEntityService(entityAppointment, "bookings", svc.deps))
	ctx := txContext()
	sale := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: "sale-1", CustomerID: "cu-1"}
	invoice := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "inv-x", CustomerID: "cu-1"}
	line := []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-till", Quantity: 1}}
	credit := plugincaps.BillingReversal{AppointmentID: "ap-till", Quantity: 1, Ref: "cn-1"}
	bill := func(src plugincaps.BillingSource) func() error {
		return func() error { _, err := svc.BillSource(ctx, src, line); return err }
	}
	for _, step := range []struct {
		what    string
		do      func() error
		changed string
		to      any
	}{
		{"a till sale bills it", bill(sale), "sale_id", "sale-1"},
		{"the same sale again", bill(sale), "", nil},
		{"the sale is voided", func() error { return svc.ReverseSource(ctx, sale, plugincaps.BillingReversal{Ref: "void"}) }, "sale_id", nil},
		{"an invoice bills it", bill(invoice), "invoice_id", "inv-x"},
		{"the invoice is credited", func() error { return svc.ReverseSource(ctx, invoice, credit) }, "invoice_id", nil},
		{"the credit note is voided", func() error { return svc.UndoReversal(ctx, invoice, credit) }, "invoice_id", "inv-x"},
	} {
		box.told = nil
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		if step.changed == "" {
			if len(box.told) != 0 {
				t.Errorf("%s: told %v", step.what, box.told)
			}
			continue
		}
		if len(box.told) != 1 {
			t.Fatalf("%s: told %d times, want once", step.what, len(box.told))
		}
		got := box.told[0]
		if change, _ := events.RecordChangeOf(got); got.Type != events.EntityUpdated || change != events.RecordUpdated ||
			got.EntityID != "ap-till" || got.Payload[step.changed] != step.to || got.Payload["customer_id"] != "cu-1" {
			t.Errorf("%s: told %s of %s: %v", step.what, got.Type, got.EntityID, got.Payload)
		}
	}

	box.told = nil
	if err := svc.CompleteBooking(ctx, appointment(t, repo, "ap-1")); err != nil || invoices.calls != 1 {
		t.Fatalf("complete: %v, %d invoices", err, invoices.calls)
	}
	if len(box.told) != 0 {
		t.Errorf("the invoice of a booking being completed told of it before it was saved: %v", box.told)
	}
}
