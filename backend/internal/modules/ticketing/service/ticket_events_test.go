package service

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// outbox keeps the events it is given.
type outbox struct{ told []events.Event }

func (o *outbox) Enqueue(_ context.Context, event events.Event) error {
	o.told = append(o.told, event)
	return nil
}

// about are the events told of a record type since the last call.
func (o *outbox) about(entity string) []events.Event {
	var out []events.Event
	for _, event := range o.told {
		if event.Payload["entity_type"] == entity {
			out = append(out, event)
		}
	}
	return out
}

// voiding stores the status a void gives a row, and hands out rows of its own,
// as the database does.
type voiding struct{ *testutil.MockEntityRepository }

func (r voiding) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	row, err := r.MockEntityRepository.Create(ctx, entity, payload)
	return maps.Clone(row), err
}

func (r voiding) Void(ctx context.Context, entity, id, reason string) (map[string]any, error) {
	row, err := r.Update(ctx, entity, id, map[string]any{"status": "voided", "voided": true, "void_reason": reason})
	return maps.Clone(row), err
}

func toldFixture(t *testing.T) (*Service, *testutil.MockEntityRepository, *outbox) {
	t.Helper()
	_, repo, deps := billingFixture(t)
	box := &outbox{}
	deps.CRUD, deps.Outbox = crud.NewCRUDPort(voiding{repo}), box
	for _, entity := range []string{"IssuedTicket", "TicketType"} {
		crud.Register(entity, crud.NewEntityService(entity, "ticketing", deps))
	}
	return New(deps), repo, box
}

func moved(event events.Event) string {
	_, status := events.RecordChangeOf(event)
	return status
}

// A ticket is told of when it is issued and when it is given back, once each
// time, and a ticket type when its last one is sold.
func TestTicketsAreToldOf(t *testing.T) {
	svc, repo, box := toldFixture(t)
	ctx := txContext()
	if _, err := repo.Update(ctx, "TicketType", "tt-1", map[string]any{"quantity_available": 3}); err != nil {
		t.Fatal(err)
	}
	src := saleSource("sale-1")
	billed, err := svc.BillSource(ctx, src, []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 2, UnitNet: 25}})
	if err != nil {
		t.Fatal(err)
	}
	issued := box.about("IssuedTicket")
	if len(issued) != 2 || len(box.about("TicketType")) != 0 {
		t.Fatalf("two tickets of three sold: told %v", box.told)
	}
	for i, event := range issued {
		change, _ := events.RecordChangeOf(event)
		if change != events.RecordCreated || event.EntityID != billed[i].ID || event.Payload["sale_id"] != "sale-1" ||
			event.Payload["customer_id"] != "cu-1" || event.Payload["ticket_code"] != billed[i].Code {
			t.Fatalf("told %s of %s: %v", event.Type, event.EntityID, event.Payload)
		}
	}

	box.told = nil
	if _, err := svc.BillSource(ctx, saleSource("sale-2"), []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	if last := box.about("TicketType"); len(last) != 1 || last[0].Payload["quantity_available"] != int64(0) || last[0].Payload["event_id"] != "ev-1" {
		t.Fatalf("the last ticket was sold: told %v", last)
	}

	box.told = nil
	if err := svc.ReverseSource(ctx, src, plugincaps.BillingReversal{Ref: "ret-1"}); err != nil {
		t.Fatal(err)
	}
	back := box.about("IssuedTicket")
	if len(back) != 2 || slices.ContainsFunc(back, func(e events.Event) bool {
		return moved(e) != "voided" || e.Payload["refund_ref"] != "ret-1" || e.Payload[events.PayloadOldStatus] != "issued"
	}) {
		t.Fatalf("two tickets given back: told %v", back)
	}
}

// A ticket the event's cancellation voided before is told of again when it is
// refunded, without a move of its status.
func TestARefundOfAVoidedTicketIsToldOf(t *testing.T) {
	svc, repo, box := toldFixture(t)
	repo.Seed("IssuedTicket", map[string]any{"id": "it-1", "ticket_type_id": "tt-1", "event_id": "ev-1", "status": "voided", "voided": true, "sale_id": "sale-c", "source_line": 0, "source_unit": 0})
	if err := svc.ReverseSource(txContext(), saleSource("sale-c"), plugincaps.BillingReversal{Ref: "ret-c"}); err != nil {
		t.Fatal(err)
	}
	if len(box.told) != 1 || box.told[0].Type != events.EntityUpdated || moved(box.told[0]) != "" || box.told[0].Payload["refund_ref"] != "ret-c" {
		t.Fatalf("told %v", box.told)
	}
}

func TestVoidingATicketIsToldOf(t *testing.T) {
	svc, repo, box := toldFixture(t)
	repo.Seed("IssuedTicket", map[string]any{"id": "it-1", "ticket_type_id": "tt-free", "event_id": "ev-1", "status": "issued"})
	if _, err := svc.VoidTicket(txContext(), VoidTicketRequest{ID: "it-1", Reason: "changed mind"}); err != nil {
		t.Fatal(err)
	}
	if len(box.told) != 1 || moved(box.told[0]) != "voided" || box.told[0].Payload["void_reason"] != "changed mind" {
		t.Fatalf("told %v", box.told)
	}

	// The ticket of an offline sale for an event cancelled since is told of
	// twice: it was sold, and it is void.
	box.told = nil
	if _, err := repo.Update(context.Background(), "Event", "ev-1", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatal(err)
	}
	late := saleSource("sale-late")
	late.Replay = true
	if _, err := svc.BillSource(txContext(), late, []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	if len(box.told) != 2 || box.told[0].Type != events.EntityCreated || moved(box.told[1]) != "voided" {
		t.Fatalf("told %v", box.told)
	}
}
