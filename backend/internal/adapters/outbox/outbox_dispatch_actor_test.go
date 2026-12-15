package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// noDeliveriesDB has no readable delivery records, so every subscriber runs.
type noDeliveriesDB struct{ stubDBTX }

func (*noDeliveriesDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("deliveries unavailable")
}

// roundTrip enqueues event and delivers the stored row to a subscriber, the
// way the poller does, returning the event the subscriber received.
func roundTrip(t *testing.T, ctx context.Context, event events.Event) events.Event {
	t.Helper()
	db := &execCaptureDB{}
	if err := NewPostgresOutbox(db).Enqueue(ctx, event); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	stored, ok := db.args[5].([]byte)
	if !ok {
		t.Fatalf("payload arg type=%T want []byte", db.args[5])
	}
	var payload map[string]any
	if err := json.Unmarshal(stored, &payload); err != nil {
		t.Fatalf("stored payload: %v", err)
	}

	bus := events.NewBus()
	var received []events.Event
	bus.Subscribe(event.Type, "test.capture", func(_ context.Context, e events.Event) error {
		received = append(received, e)
		return nil
	})
	row := pendingOutboxRow{
		id: "row-1", eventType: string(event.Type), tenantID: event.TenantID,
		companyID: event.CompanyID, entityID: event.EntityID, createdAt: time.Now(),
	}
	if _, err := NewPostgresOutbox(&noDeliveriesDB{}).publishOutboxEvent(context.Background(), bus, row, payload); err != nil {
		t.Fatalf("publishOutboxEvent: %v", err)
	}
	if len(received) != 1 {
		t.Fatalf("subscriber received %d events, want 1", len(received))
	}
	return received[0]
}

func TestOutboxRoundTrip_RestoresActor(t *testing.T) {
	t.Parallel()

	callerPayload := map[string]any{"total": "12.50"}
	got := roundTrip(t, context.Background(), events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		ActorID:   "user-7",
		EntityID:  "sale-1",
		Payload:   callerPayload,
	})

	if got.ActorID != "user-7" {
		t.Fatalf("ActorID after the outbox = %q, want the enqueued actor", got.ActorID)
	}
	if _, leaked := got.Payload[actorPayloadKey]; leaked {
		t.Fatalf("subscriber payload still carries %q: %v", actorPayloadKey, got.Payload)
	}
	if got.Payload["total"] != "12.50" {
		t.Fatalf("payload = %v, want the enqueued payload", got.Payload)
	}
	if len(callerPayload) != 1 {
		t.Fatalf("Enqueue modified the caller's payload: %v", callerPayload)
	}
}

func TestOutboxRoundTrip_NoActorStaysEmpty(t *testing.T) {
	t.Parallel()

	got := roundTrip(t, context.Background(), events.Event{
		Type:     events.SaleCreated,
		TenantID: "tenant-1",
		EntityID: "sale-1",
		Payload:  map[string]any{"total": "1"},
	})
	if got.ActorID != "" {
		t.Fatalf("ActorID = %q, want empty for an event without an actor", got.ActorID)
	}
	if len(got.Payload) != 1 {
		t.Fatalf("payload = %v, want it untouched", got.Payload)
	}
}

// Modules that enqueue events themselves (not through the generic CRUD
// service) must still mark the workflow run whose write caused the event, or
// the workflow event listener cannot stop a self-triggering loop.
func TestOutboxRoundTrip_StampsWorkflowOrigin(t *testing.T) {
	t.Parallel()

	ctx := events.WithWorkflowOrigin(context.Background(), events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 2})
	got := roundTrip(t, ctx, events.Event{
		Type:     events.StockUpdated,
		TenantID: "tenant-1",
		EntityID: "product-1",
		Payload:  map[string]any{"qty": 3},
	})

	origin, ok := events.WorkflowOriginFromPayload(got.Payload)
	if !ok {
		t.Fatalf("payload carries no workflow origin: %v", got.Payload)
	}
	if origin.WorkflowID != "wf-1" || origin.Depth != 2 {
		t.Fatalf("origin = %+v, want workflow wf-1 at depth 2", origin)
	}
}
