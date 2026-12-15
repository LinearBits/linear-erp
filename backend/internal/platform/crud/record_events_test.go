package crud

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func recordEventService(t *testing.T, cfg EntityConfig, seed ...map[string]any) (*CRUDService, *lifecycleOutbox) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(cfg.EntityName, seed...)
	outbox := &lifecycleOutbox{}
	return NewCRUDService(cfg, NewCRUDPort(repo), nil, nil, outbox, testutil.NoOpTxManager{}), outbox
}

func marked(evts []events.Event) []events.Event {
	var out []events.Event
	for _, e := range evts {
		if change, _ := events.RecordChangeOf(e); change != "" {
			out = append(out, e)
		}
	}
	return out
}

// Every write publishes exactly one event marked as its record change: the
// entity's own event when it has one, else the generic one.
func TestRecordEvents_OneMarkedEventPerWrite(t *testing.T) {
	t.Run("create without an own event", func(t *testing.T) {
		svc, outbox := recordEventService(t, EntityConfig{EntityName: "Note"})
		if _, err := svc.Create(context.Background(), map[string]any{"title": "x", "status": "open"}); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 1 || outbox.events[0].Type != events.EntityCreated ||
			outbox.events[0].Payload[events.PayloadNewStatus] != "open" || outbox.events[0].Payload["entity_type"] != "Note" {
			t.Fatalf("events = %+v", outbox.events)
		}
	})
	t.Run("create with an own event", func(t *testing.T) {
		svc, outbox := recordEventService(t, EntityConfig{EntityName: "Customer", EventCreated: events.CustomerCreated})
		if _, err := svc.Create(context.Background(), map[string]any{"name": "Mona"}); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 1 || outbox.events[0].Type != events.CustomerCreated || len(marked(outbox.events)) != 1 {
			t.Fatalf("events = %+v", outbox.events)
		}
	})
	t.Run("update moving the status, own update and status events", func(t *testing.T) {
		svc, outbox := recordEventService(t, EntityConfig{
			EntityName: "RFQ", EventUpdated: events.CustomerUpdated,
			StatusEvents: map[string]events.Type{"awarded": events.RFQAwarded},
		}, map[string]any{"id": "r1", "status": "sent", "title": "Paper"})
		if _, err := svc.Update(context.Background(), "r1", map[string]any{"status": "awarded"}); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 2 || outbox.events[0].Type != events.CustomerUpdated || outbox.events[1].Type != events.RFQAwarded {
			t.Fatalf("events = %+v", outbox.events)
		}
		m := marked(outbox.events)
		if len(m) != 1 || m[0].Payload[events.PayloadOldStatus] != "sent" || m[0].Payload[events.PayloadNewStatus] != "awarded" {
			t.Fatalf("marked = %+v", m)
		}
		if outbox.events[1].Payload["title"] != "Paper" {
			t.Fatalf("a status event carries the row as written, got %v", outbox.events[1].Payload)
		}
	})
	t.Run("update moving the status, no own event", func(t *testing.T) {
		svc, outbox := recordEventService(t, EntityConfig{EntityName: "Vendor"}, map[string]any{"id": "v1", "status": "active"})
		if _, err := svc.Update(context.Background(), "v1", map[string]any{"status": "suspended"}); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 1 || outbox.events[0].Type != events.EntityStatusChanged {
			t.Fatalf("events = %+v", outbox.events)
		}
	})
	t.Run("update keeping the status", func(t *testing.T) {
		svc, outbox := recordEventService(t, EntityConfig{EntityName: "Vendor"}, map[string]any{"id": "v1", "status": "active"})
		if _, err := svc.Update(context.Background(), "v1", map[string]any{"status": "active", "name": "Acme"}); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 1 || outbox.events[0].Type != events.EntityUpdated || outbox.events[0].Payload[events.PayloadNewStatus] != nil {
			t.Fatalf("events = %+v", outbox.events)
		}
	})
}

// A record that is only switched on and off has a status too: active or inactive.
func TestRecordEvents_SwitchedRecordsMoveBetweenActiveAndInactive(t *testing.T) {
	svc, outbox := recordEventService(t, EntityConfig{EntityName: "Product", EventUpdated: events.ProductUpdated},
		map[string]any{"id": "p1", "name": "Espresso", "is_active": true})
	if _, err := svc.Update(context.Background(), "p1", map[string]any{"is_active": false}); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 || outbox.events[0].Type != events.ProductUpdated {
		t.Fatalf("events = %+v", outbox.events)
	}
	if p := outbox.events[0].Payload; p[events.PayloadOldStatus] != "active" || p[events.PayloadNewStatus] != "inactive" || p["name"] != "Espresso" {
		t.Fatalf("payload = %v", p)
	}
}

// A status a module wrote through the raw port is published as the service
// would publish it.
func TestPublishStatusChange_UsesTheRegisteredServicesStatusEvents(t *testing.T) {
	svc, outbox := recordEventService(t, EntityConfig{
		EntityName:   "RecordEventsProbe",
		StatusEvents: map[string]events.Type{"received": events.StockTransferReceived},
	})
	Register("RecordEventsProbe", svc)
	before := map[string]any{"id": "x1", "status": "in_transit", "number": "TR-1"}
	if err := PublishStatusChange(context.Background(), "RecordEventsProbe", "x1", before, map[string]any{"status": "received"}); err != nil {
		t.Fatal(err)
	}
	if err := PublishStatusChange(context.Background(), "RecordEventsProbe", "x1", before, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatal(err)
	}
	if err := PublishStatusChange(context.Background(), "RecordEventsProbe", "x1", before, map[string]any{"status": "in_transit"}); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 2 || outbox.events[0].Type != events.StockTransferReceived || outbox.events[1].Type != events.EntityStatusChanged {
		t.Fatalf("events = %+v", outbox.events)
	}
	if p := outbox.events[0].Payload; p["number"] != "TR-1" || p[events.PayloadOldStatus] != "in_transit" || p["entity_type"] != "RecordEventsProbe" {
		t.Fatalf("payload = %v", p)
	}
	if err := PublishStatusChange(context.Background(), "NoSuchEntity", "x1", before, map[string]any{"status": "done"}); err != nil {
		t.Fatalf("an entity without a service publishes nothing, got %v", err)
	}
}
