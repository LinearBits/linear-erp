package service

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A cancelled event's unused tickets are voided with it, so none admits
// anyone; used tickets and other events' tickets are left alone.
func TestCancelEventVoidsItsUnusedTickets(t *testing.T) {
	deps, repo := depstest.Stored(t, "Event", map[string]any{
		"id": "e-1", "name": "Annual Summit", "starts_at": "2026-08-01T10:00:00Z", "status": "published",
	})
	repo.Seed(issuedTicketEntity,
		map[string]any{"id": "t-sold", "event_id": "e-1", "status": "issued"},
		map[string]any{"id": "t-used", "event_id": "e-1", "status": "checked_in"},
		map[string]any{"id": "t-other", "event_id": "e-2", "status": "issued"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	raw, _ := json.Marshal(map[string]any{"id": "e-1", "reason": "Venue flooded"})
	if _, err := reg.Dispatch(context.Background(), "cancelEvent", raw); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	voided := func(id string) bool {
		rows, _, err := repo.List(context.Background(), issuedTicketEntity, map[string]any{"id": id}, 1, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("ticket %s: rows=%v err=%v", id, rows, err)
		}
		return rows[0]["voided_at"] != nil
	}
	if !voided("t-sold") {
		t.Fatal("the unused ticket of the cancelled event was not voided")
	}
	if voided("t-used") || voided("t-other") {
		t.Fatal("a used ticket or another event's ticket was voided")
	}
}

// outbox keeps the events it is given.
type outbox struct{ told []events.Event }

func (o *outbox) Enqueue(_ context.Context, event events.Event) error {
	o.told = append(o.told, event)
	return nil
}

// voiding stores the status a void gives a row, as the database does.
type voiding struct{ *testutil.MockEntityRepository }

func (r voiding) Void(ctx context.Context, entity, id, reason string) (map[string]any, error) {
	row, err := r.Update(ctx, entity, id, map[string]any{"status": "voided", "voided": true, "void_reason": reason})
	return maps.Clone(row), err
}

// Cancelling an event cancels its sessions that are not over, and tells of each
// session and each ticket it voids.
func TestCancelEventCancelsItsSessionsAndTellsOfAll(t *testing.T) {
	deps, repo := depstest.Stored(t, "Customer", map[string]any{"id": "cu-1"})
	repo.Seed("Event", map[string]any{"id": "e-1", "name": "Annual Summit", "starts_at": "2026-08-01T10:00:00Z", "status": "active"})
	repo.Seed(eventstypes.EntityEventSession,
		map[string]any{"id": "s-held", "event_id": "e-1", "status": "completed"},
		map[string]any{"id": "s-next", "event_id": "e-1", "status": "scheduled"},
		map[string]any{"id": "s-now", "event_id": "e-1", "status": "active"},
		map[string]any{"id": "s-other", "event_id": "e-2", "status": "scheduled"},
	)
	repo.Seed(issuedTicketEntity,
		map[string]any{"id": "t-sold", "event_id": "e-1", "status": "issued", "customer_id": "cu-1"},
		map[string]any{"id": "t-used", "event_id": "e-1", "status": "checked_in"},
	)
	box := &outbox{}
	deps.CRUD, deps.Outbox = crud.NewCRUDPort(voiding{repo}), box
	for _, entity := range []string{"Event", eventstypes.EntityEventSession, issuedTicketEntity} {
		crud.Register(entity, crud.NewEntityService(entity, "events", deps))
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	if _, err := reg.Dispatch(context.Background(), "cancelEvent", json.RawMessage(`{"id":"e-1","reason":"Venue flooded"}`)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	for id, want := range map[string]string{"s-held": "completed", "s-next": "cancelled", "s-now": "cancelled", "s-other": "scheduled"} {
		if row, _ := repo.Get(context.Background(), eventstypes.EntityEventSession, id); row["status"] != want {
			t.Errorf("session %s is %v, want %s", id, row["status"], want)
		}
	}
	told := map[string]string{}
	for _, event := range box.told {
		if _, status := events.RecordChangeOf(event); told[event.EntityID] == "" && status != "" {
			told[event.EntityID] = status
			continue
		}
		t.Errorf("told %s of %s: %v", event.Type, event.EntityID, event.Payload)
	}
	if want := map[string]string{"s-next": "cancelled", "s-now": "cancelled", "t-sold": "voided", "e-1": "cancelled"}; !maps.Equal(told, want) {
		t.Errorf("told of %v, want %v", told, want)
	}
}
