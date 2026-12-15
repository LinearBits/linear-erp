package events

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PublishDomainEvent emits a domain event via outbox (when configured) or the event bus.
// Enqueue failures are returned so callers can roll back the business transaction.
func PublishDomainEvent(
	ctx context.Context,
	bus *Bus,
	outbox OutboxWriter,
	eventType Type,
	tenantID, companyID, entityID, entityType string,
	payload map[string]any,
) error {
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
