package events

import (
	"context"
	"log/slog"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PublishDomainEvent emits a domain event via outbox (when configured) or the event bus.
// Enqueue failures are returned so callers can roll back the business transaction.
// A company's own rule may refuse the change the event announces (rulehooks);
// that is an answer for the caller, not a failure.
func PublishDomainEvent(
	ctx context.Context,
	bus *Bus,
	outbox OutboxWriter,
	eventType Type,
	tenantID, companyID, entityID, entityType string,
	payload map[string]any,
) error {
	event := newDomainEvent(ctx, eventType, tenantID, companyID, entityID, entityType, payload)
	if outbox != nil {
		logging.DomainEvent(
			ctx, "events.domain.enqueue_started",
			slog.String("event_type", string(eventType)),
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("entity_id", entityID),
			slog.String("entity_type", entityType),
		)
		// The outbox is the durability mechanism (event persisted in the same tx as
		// the business mutation). A dropped Enqueue silently breaks at-least-once
		// delivery for every downstream subscriber, so it must be surfaced — never
		// fall back to the non-transactional bus here, as that would deliver an event
		// for a write that may still roll back.
		if err := outbox.Enqueue(ctx, event); err != nil {
			if apperr.IsClientStatus(err) {
				return err
			}
			logging.InfraEvent(ctx, slog.LevelError, "events.domain.enqueue_failed",
				slog.String("event_type", string(eventType)),
				slog.String("tenant_id", tenantID),
				slog.String("company_id", companyID),
				slog.String("entity_id", entityID),
				slog.String("entity_type", entityType),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				slog.Bool(logging.FieldRetryable, true),
				logging.ErrorAttr(err),
			)
			return err
		}
		logging.DomainEvent(
			ctx, "events.domain.enqueued",
			slog.String("event_type", string(eventType)),
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("entity_id", entityID),
			slog.String("entity_type", entityType),
		)
		return nil
	}
	if bus != nil {
		logging.DomainEvent(
			ctx, "events.domain.publish_inline",
			slog.String("event_type", string(eventType)),
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("entity_id", entityID),
			slog.String("entity_type", entityType),
		)
		bus.Publish(ctx, event)
		return nil
	}
	logging.InfraEvent(
		ctx, slog.LevelWarn, "events.domain.dropped_no_sink",
		slog.String("event_type", string(eventType)),
		slog.String("tenant_id", tenantID),
		slog.String("company_id", companyID),
		slog.String("entity_id", entityID),
		slog.String("entity_type", entityType),
		slog.String(logging.FieldFailureReason, "no_outbox_or_bus"),
	)
	return nil
}

func newDomainEvent(
	ctx context.Context,
	eventType Type,
	tenantID, companyID, entityID, entityType string,
	payload map[string]any,
) Event {
	if payload == nil {
		payload = make(map[string]any)
	}
	if entityType != "" {
		payload["entity_type"] = entityType
	}
	StampWorkflowOrigin(ctx, payload)
	scope := tenant.FromContext(ctx)
	event := Event{
		Type:             eventType,
		TenantID:         tenantID,
		CompanyID:        companyID,
		ActorID:          scope.UserID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		EntityID:         entityID,
		Payload:          payload,
	}
	event.NormalizeEnvelope()
	return event
}

// EntityPayload is one event of PublishDomainEvents: its payload and the record
// it is about.
type EntityPayload struct {
	EntityID string
	Payload  map[string]any
}

// PublishDomainEvents is PublishDomainEvent for several events of one type, in
// order. An outbox that takes batches gets them in one; the events are then
// stamped a microsecond or more apart, since delivery is in timestamp order.
func PublishDomainEvents(
	ctx context.Context,
	bus *Bus,
	outbox OutboxWriter,
	eventType Type,
	tenantID, companyID, entityType string,
	about []EntityPayload,
) error {
	batcher, ok := outbox.(BatchOutboxWriter)
	if !ok || len(about) < 2 {
		for _, it := range about {
			if err := PublishDomainEvent(ctx, bus, outbox, eventType, tenantID, companyID, it.EntityID, entityType, it.Payload); err != nil {
				return err
			}
		}
		return nil
	}
	batch := make([]Event, len(about))
	var last time.Time
	for i, it := range about {
		batch[i] = newDomainEvent(ctx, eventType, tenantID, companyID, it.EntityID, entityType, it.Payload)
		at := time.Now().Truncate(time.Microsecond)
		if !at.After(last) {
			at = last.Add(time.Microsecond)
		}
		batch[i].Timestamp, last = at, at
	}
	attrs := []slog.Attr{
		slog.String("event_type", string(eventType)),
		slog.String("tenant_id", tenantID),
		slog.String("company_id", companyID),
		slog.String("entity_type", entityType),
		slog.Int("events", len(batch)),
	}
	logging.DomainEvent(ctx, "events.domain.enqueue_started", attrs...)
	if err := batcher.EnqueueBatch(ctx, batch); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		logging.InfraEvent(ctx, slog.LevelError, "events.domain.enqueue_failed", append(attrs,
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.Bool(logging.FieldRetryable, true),
			logging.ErrorAttr(err),
		)...)
		return err
	}
	logging.DomainEvent(ctx, "events.domain.enqueued", attrs...)
	return nil
}
