package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// errDeliveryFailed reports that at least one subscriber failed, panicked or
// timed out; the subscribers that succeeded are recorded and skipped on retry.
var errDeliveryFailed = errors.New("event handler failed or timed out")

// actorPayloadKey carries an event's actor through the outbox. The table has
// no actor column, so Enqueue stores the actor inside payload_json under this
// key and dispatch moves it back to Event.ActorID before subscribers run.
const actorPayloadKey = "_actor_id"

// persistedPayload returns what Enqueue stores as an event's payload: the
// payload itself plus the envelope data the row has no column for, the actor
// and the workflow run (if any) whose write caused the event. Stamping the
// origin here covers every publisher, so a workflow cannot re-trigger itself
// through a module that enqueues events on its own. The caller's map is not
// modified.
func persistedPayload(ctx context.Context, event events.Event) map[string]any {
	_, fromWorkflow := events.WorkflowOriginFromContext(ctx)
	if event.ActorID == "" && !fromWorkflow {
		return event.Payload
	}
	payload := make(map[string]any, len(event.Payload)+2)
	maps.Copy(payload, event.Payload)
	if event.ActorID != "" {
		payload[actorPayloadKey] = event.ActorID
	}
	events.StampWorkflowOrigin(ctx, payload)
	return payload
}

// takeActor removes the actor persistedPayload stored and returns it.
func takeActor(payload map[string]any) string {
	actor, _ := payload[actorPayloadKey].(string)
	delete(payload, actorPayloadKey)
	return actor
}

// publishOutboxEvent delivers an outbox row to the bus, skipping subscribers
// that handled it on an earlier attempt (on any replica), and returns the
// subscribers that handled it now. It returns nil when every remaining
// subscriber handled the event; otherwise the ones that succeeded are recorded
// for the retry (or a dead-letter replay).
func (o *PostgresOutbox) publishOutboxEvent(
	ctx context.Context,
	bus *events.Bus,
	row pendingOutboxRow,
	payload map[string]any,
) (succeeded []string, err error) {
	// The row stores a placeholder for an event published without a company;
	// subscribers get the event as it was published.
	companyID := row.companyID
	if companyID == outboxUnknownCompanyID {
		companyID = ""
	}
	// Subscribers act for the event's tenant: RLS is confined to it (the poller
	// itself runs with bypass to read every tenant's rows). Tenant-less
	// platform events keep the bypass.
	dispatchCtx := logging.WithAuditScope(ctx, row.tenantID, companyID, "")
	if row.tenantID != "" {
		dispatchCtx = tenant.WithScope(dispatchCtx, tenant.Scope{
			TenantID:  row.tenantID,
			CompanyID: companyID,
			Role:      tenant.FromContext(ctx).Role,
		})
	}
	evt := events.Event{
		Type:          events.Type(row.eventType),
		Version:       row.schemaVersion,
		SchemaVersion: events.SchemaVersionFromInt(row.schemaVersion),
		TenantID:      row.tenantID,
		CompanyID:     companyID,
		ActorID:       takeActor(payload),
		EntityID:      row.entityID,
		Payload:       payload,
		Timestamp:     row.createdAt,
		DedupKey:      row.dedupKey,
	}
	evt.NormalizeEnvelope()

	defer func() {
		// The bus recovers subscriber panics; this guards the bus itself.
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			if len(stack) > 8*1024 {
				stack = stack[:8*1024] + "...[truncated]"
			}
			logging.InfraEvent(
				dispatchCtx, slog.LevelError, "outbox.dispatch.panic",
				slog.String("outbox_id", row.id),
				slog.String("event_type", row.eventType),
				slog.Any("panic", r),
				slog.String("stack", stack),
			)
			err = fmt.Errorf("handler panic: %v", r)
		}
	}()
	ok, succeeded := bus.PublishSkipping(dispatchCtx, evt, o.deliveredSubscribers(ctx, row.id))
	if ok {
		return succeeded, nil
	}
	o.recordDeliveredSubscribers(ctx, row.id, row.tenantID, succeeded)
	return succeeded, errDeliveryFailed
}
