package service

import (
	"context"
	"maps"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Record types of the POS device records. They are not CRUD entities (their
// writes go through this module's own store), so their record events are
// published here, shaped like the CRUD ones: a generic record event marked
// as the write's record change, which the workflow "any record" trigger can
// narrow to the record type and status.
const (
	recordPosDevice         = "PosDevice"
	recordPosDeviceLink     = "PosDeviceLink"
	recordPosTenantSecurity = "PosTenantSecurity"
)

// recordEvent is one record change of a POS device record.
type recordEvent struct {
	eventType  events.Type
	entityType string
	id         string
	companyID  string
	change     string
	oldStatus  string
	newStatus  string
	payload    map[string]any
}

// publishRecordEvent enqueues ev in the outbox, in ctx's transaction when
// there is one.
func (s *service) publishRecordEvent(ctx context.Context, tenantID string, ev recordEvent) error {
	if s.deps.Outbox == nil {
		return nil
	}
	payload := events.MarkRecordChange(maps.Clone(ev.payload), ev.change, ev.oldStatus, ev.newStatus)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["id"] = ev.id
	payload["entity_type"] = ev.entityType
	payload["entity_name"] = ev.entityType
	if ev.newStatus != "" {
		payload["status"] = ev.newStatus
	}
	events.StampWorkflowOrigin(ctx, payload)
	scope := tenant.FromContext(ctx)
	return s.deps.Outbox.Enqueue(ctx, events.Event{
		Type:             ev.eventType,
		TenantID:         tenantID,
		CompanyID:        ev.companyID,
		ActorID:          scope.UserID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		EntityID:         ev.id,
		Payload:          payload,
		DedupKey:         ev.id + "." + string(ev.eventType) + "." + uuid.NewString(),
	})
}

// inTx runs fn in a transaction (the caller's, when ctx has one) so a record
// write and its event commit together.
func (s *service) inTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.deps.TxMgr == nil {
		return fn(ctx)
	}
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error { return fn(txCtx) })
}

// deviceCreatedEvent is the record event of a newly bound device.
func deviceCreatedEvent(rec deviceEventFields) recordEvent {
	return recordEvent{
		eventType: events.EntityCreated, entityType: recordPosDevice, id: rec.id, companyID: rec.companyID,
		change: events.RecordCreated, newStatus: "active",
		payload: map[string]any{
			"register_id": rec.registerID,
			"label":       rec.label,
			"bound_by":    rec.boundBy,
			"link_id":     rec.linkID,
		},
	}
}

type deviceEventFields struct {
	id, companyID, registerID, label, boundBy, linkID string
}
