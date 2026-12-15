// Package authevents publishes the auth module's domain events.
package authevents

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Publisher sends tenant events through the outbox (or the bus when there is
// no outbox). Tenant-less events go to the bus and are audit-logged.
type Publisher struct {
	bus           *events.Bus
	outbox        events.OutboxWriter
	requireOutbox bool
}

// RequireOutbox refuses to fall back to the in-process bus for tenant events.
// Production boots call this so a missing outbox is visible instead of silent.
func (p *Publisher) RequireOutbox() {
	if p != nil {
		p.requireOutbox = true
	}
}

// NewPublisher returns a Publisher over bus and outbox; either may be nil.
func NewPublisher(bus *events.Bus, outbox events.OutboxWriter) *Publisher {
	return &Publisher{bus: bus, outbox: outbox}
}

// Publish sends an auth event whose actor is the caller in ctx.
func (p *Publisher) Publish(ctx context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) {
	p.PublishAs(ctx, eventType, tenantID, companyID, entityID, tenant.FromContext(ctx).UserID, payload)
}

// PublishAs sends an auth event with an explicit actor.
func (p *Publisher) PublishAs(
	ctx context.Context,
	eventType events.Type,
	tenantID, companyID, entityID, actorID string,
	payload map[string]any,
) {
	if p.bus == nil && p.outbox == nil {
		return
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	if _, ok := payload["entity_type"]; !ok {
		payload["entity_type"] = "Auth"
	}
	scope := tenant.FromContext(ctx)
	event := events.Event{
		Type:             eventType,
		TenantID:         tenantID,
		CompanyID:        companyID,
		ActorID:          actorID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		EntityID:         entityID,
		Payload:          payload,
	}
	if strings.TrimSpace(event.TenantID) == "" {
		if p.bus != nil {
			p.bus.Publish(ctx, event)
		}
		logging.LogAuditTrail(ctx, "auth.event.tenantless_audited", "Auth", event.EntityID, string(event.Type),
			slog.String(logging.FieldFailureLocation, "authevents.Publisher"),
			slog.Bool("published_to_bus", p.bus != nil),
		)
		return
	}
	if p.outbox != nil {
		if err := p.outbox.Enqueue(outboxContext(ctx, event), event); err != nil {
			LogFailure(ctx, "auth.event.enqueue_failed", err,
				slog.String(logging.FieldFailureLocation, "authevents.Publisher"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				slog.String("event_type", string(event.Type)),
			)
		}
		return
	}
	if p.requireOutbox {
		LogFailure(ctx, "auth.event.outbox_required", fmt.Errorf("auth event %s has no outbox", event.Type),
			slog.String(logging.FieldFailureLocation, "authevents.Publisher"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("event_type", string(event.Type)),
		)
		return
	}
	if p.bus != nil {
		p.bus.Publish(ctx, event)
	}
}

// outboxContext scopes the outbox write to the event's tenant when the caller
// has no tenant of its own. A sign-in is authenticated before any request scope
// exists, and row-level security refuses an outbox row whose tenant is not the
// session's.
func outboxContext(ctx context.Context, event events.Event) context.Context {
	if strings.TrimSpace(tenant.FromContext(ctx).TenantID) != "" {
		return ctx
	}
	return tenant.WithScope(ctx, tenant.Scope{
		TenantID:  event.TenantID,
		CompanyID: event.CompanyID,
		UserID:    event.ActorID,
	})
}

// LoginFailed records a refused sign-in.
func (p *Publisher) LoginFailed(ctx context.Context, tenantID, email, userID, reason string) {
	payload := map[string]any{"reason": reason}
	if email != "" {
		payload["email"] = email
	}
	p.Publish(ctx, events.AuthLoginFailed, tenantID, "", userID, payload)
}

// LoginSucceeded records a sign-in; the user is the actor.
func (p *Publisher) LoginSucceeded(ctx context.Context, tenantID, companyID, role, employeeID, userID, email string) {
	payload := map[string]any{"role": role}
	if email != "" {
		payload["email"] = email
	}
	if employeeID != "" {
		payload["employee_id"] = employeeID
	}
	p.PublishAs(ctx, events.AuthLoginSucceeded, tenantID, companyID, userID, userID, payload)
}

// MFARequired records a sign-in that stopped at the second factor.
func (p *Publisher) MFARequired(ctx context.Context, tenantID, userID, email string) {
	payload := map[string]any{}
	if email != "" {
		payload["email"] = email
	}
	p.Publish(ctx, events.AuthMFARequired, tenantID, "", userID, payload)
}

// RefreshReuse records a reused refresh token (the family is revoked).
func (p *Publisher) RefreshReuse(ctx context.Context, tenantID, userID, familyID string) {
	p.Publish(ctx, events.AuthRefreshReuse, tenantID, "", userID, map[string]any{"family_id": familyID})
}

// RefreshSucceeded records a token refresh; the user is the actor.
func (p *Publisher) RefreshSucceeded(ctx context.Context, tenantID, userID string) {
	p.PublishAs(ctx, events.AuthRefreshSucceeded, tenantID, "", userID, userID, nil)
}

// SessionOpened records a tracked user session start.
func (p *Publisher) SessionOpened(
	ctx context.Context,
	tenantID, companyID, sessionID, authUserID, employeeID string,
	payload map[string]any,
) {
	if payload == nil {
		payload = make(map[string]any)
	}
	payload["entity_type"] = "UserSession"
	if authUserID != "" {
		payload["auth_user_id"] = authUserID
	}
	if employeeID != "" {
		payload["employee_id"] = employeeID
	}
	p.Publish(ctx, events.SessionOpened, tenantID, companyID, sessionID, payload)
}

// SessionClosed records a tracked user session end.
func (p *Publisher) SessionClosed(ctx context.Context, tenantID, companyID, sessionID, authUserID string, payload map[string]any) {
	if payload == nil {
		payload = make(map[string]any)
	}
	payload["entity_type"] = "UserSession"
	if authUserID != "" {
		payload["auth_user_id"] = authUserID
	}
	p.Publish(ctx, events.SessionClosed, tenantID, companyID, sessionID, payload)
}

// LogFailure logs an event that could not be published.
func LogFailure(ctx context.Context, event string, err error, attrs ...slog.Attr) {
	if err == nil {
		return
	}
	level := slog.LevelError
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	all := append([]slog.Attr{
		logging.ErrorAttr(err),
		slog.String("module", "auth"),
		slog.String(logging.FieldFailureLocation, "auth.service.publish_event"),
	}, attrs...)
	logging.InfraEvent(ctx, level, event, all...)
}
