package crud

import (
	"context"
	"fmt"
	"log/slog"
	"maps"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Record events: each write publishes one event marked as its record change
// (events.MarkRecordChange). The entity's own event wins (EventCreated,
// EventUpdated, EventDeleted, a StatusEvents entry); a write that has none
// publishes the generic entity.created, entity.updated, entity.status_changed
// or entity.deleted instead, so every record change can start a workflow and
// none starts it twice.

func (s *CRUDService) statusField() string {
	if s.cfg.StatusField != "" {
		return s.cfg.StatusField
	}
	return "status"
}

// activeField switches a record without a status column on and off; its
// status is then active or inactive.
const activeField = "is_active"

// recordStatus is a row's status: its status field, or, for a record that has
// none and is only switched on and off, "active" or "inactive".
func (s *CRUDService) recordStatus(row map[string]any) string {
	if status := Stringify(row[s.statusField()]); status != "" || s.cfg.StatusField != "" {
		return status
	}
	switch v := row[activeField].(type) {
	case bool:
		return activeStatus(v)
	case string:
		if v == "true" || v == "false" {
			return activeStatus(v == "true")
		}
	}
	return ""
}

// StatusOf is the status a write of the record would go by: the field its
// module keeps it in, or whether it is switched on.
func StatusOf(entity string, row map[string]any) string {
	return configuredAs(entity).recordStatus(row)
}

// StatusField is the field StatusOf goes by, "" for a type of record that has
// no status. has says which fields the type has.
func StatusField(entity string, has func(field string) bool) string {
	service := configuredAs(entity)
	switch field := service.statusField(); {
	case has(field):
		return field
	case service.cfg.StatusField == "" && has(activeField):
		return activeField
	}
	return ""
}

func configuredAs(entity string) *CRUDService {
	service := &CRUDService{}
	if configured, ok := Get(entity).(interface{ Config() EntityConfig }); ok {
		service.cfg = configured.Config()
	}
	return service
}

func activeStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

// writesStatus reports whether a patch can move the record's status.
func (s *CRUDService) writesStatus(patch map[string]any) bool {
	if _, ok := patch[s.statusField()]; ok {
		return true
	}
	_, ok := patch[activeField]
	return ok && s.cfg.StatusField == ""
}

func (s *CRUDService) recordScope(ctx context.Context, row map[string]any) (tenantID, companyID string) {
	scope := tenant.FromContext(ctx)
	tenantID, companyID = scope.TenantID, scope.CompanyID
	if tenantID == "" {
		tenantID = Stringify(row["tenant_id"])
	}
	if companyID == "" {
		companyID = Stringify(row["company_id"])
	}
	return tenantID, companyID
}

type ownRecordEventKey struct{}

// WithOwnRecordEvent marks a create or update whose caller publishes the
// record's own event itself, in the same transaction, marked as the record
// change (events.MarkRecordChange) — for an event that carries more than the
// row, such as pos.session.closed. The write then publishes nothing, so the
// generic record trigger is satisfied by that one event and a workflow on
// both starts once.
func WithOwnRecordEvent(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownRecordEventKey{}, true)
}

func ownRecordEvent(ctx context.Context) bool {
	own, _ := ctx.Value(ownRecordEventKey{}).(bool)
	return own
}

// asSaved is a record once the module's own follow-up of its save ran, which
// may have written to it again: what the caller gets back and what the events
// tell. A record that cannot be read any more is told as it was written.
func (s *CRUDService) asSaved(ctx context.Context, id string, written map[string]any) (map[string]any, error) {
	row, err := s.repo.Get(ctx, s.cfg.EntityName, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("read %s after its save: %w", s.cfg.EntityName, err)
	}
	if err != nil || len(row) == 0 {
		//nolint:nilerr // intentional fallback/not-found return
		return written, nil
	}
	return row, nil
}

// createdRow is a new record as its event tells it: the values it was sent
// with as they are stored, and those the database filled in. A column nobody
// filled stays out.
func createdRow(sent, stored map[string]any) map[string]any {
	row := maps.Clone(sent)
	for column, value := range stored {
		if _, given := row[column]; given || value != nil {
			row[column] = value
		}
	}
	return row
}

// publishRecordCreated publishes the created record's event: EventCreated, or
// entity.created.
func (s *CRUDService) publishRecordCreated(ctx context.Context, id string, row map[string]any) error {
	if ownRecordEvent(ctx) {
		return nil
	}
	eventType := s.cfg.EventCreated
	if eventType == "" {
		eventType = events.EntityCreated
	}
	tenantID, companyID := s.recordScope(ctx, row)
	payload := events.MarkRecordChange(maps.Clone(row), events.RecordCreated, "", s.recordStatus(row))
	return s.publishEvent(ctx, eventType, tenantID, companyID, id, payload)
}

// publishRecordUpdated publishes the events of an update: EventUpdated when
// the entity has one, the StatusEvents entry of a status the update moved
// to, and entity.status_changed or entity.updated when neither was
// published. before is the stored row (nil when it was not read), after the
// row as written.
func (s *CRUDService) publishRecordUpdated(ctx context.Context, id string, before, after map[string]any) error {
	if ownRecordEvent(ctx) {
		return nil
	}
	oldStatus, newStatus := s.recordStatus(before), s.recordStatus(after)
	moved := before != nil && newStatus != "" && newStatus != oldStatus
	if !moved {
		oldStatus, newStatus = "", ""
	}
	tenantID, companyID := s.recordScope(ctx, after)
	ctx = rulehooks.WithBefore(ctx, before)
	marked := false
	publish := func(eventType events.Type) error {
		payload := maps.Clone(after)
		if !marked {
			payload = events.MarkRecordChange(payload, events.RecordUpdated, oldStatus, newStatus)
			marked = true
		}
		return s.publishEvent(ctx, eventType, tenantID, companyID, id, payload)
	}
	if s.cfg.EventUpdated != "" {
		if err := publish(s.cfg.EventUpdated); err != nil {
			return err
		}
	}
	if moved {
		if eventType, ok := s.cfg.StatusEvents[newStatus]; ok {
			if err := publish(eventType); err != nil {
				return err
			}
		}
	}
	if marked {
		return nil
	}
	if moved {
		return publish(events.EntityStatusChanged)
	}
	return publish(events.EntityUpdated)
}

// publishRecordDeleted publishes the delete of a record with the row it had:
// EventDeleted, or entity.deleted.
func (s *CRUDService) publishRecordDeleted(ctx context.Context, id string, before map[string]any) error {
	if ownRecordEvent(ctx) {
		return nil
	}
	eventType := s.cfg.EventDeleted
	if eventType == "" {
		eventType = events.EntityDeleted
	}
	tenantID, companyID := s.recordScope(ctx, before)
	return s.publishEvent(ctx, eventType, tenantID, companyID, id,
		events.MarkRecordChange(maps.Clone(before), events.RecordDeleted, "", ""))
}

// publishStatusChange publishes a status move written past the service (the
// raw CRUD port): the StatusEvents entry of the new status, else
// entity.status_changed. Nothing is published when the status did not move.
func (s *CRUDService) publishStatusChange(ctx context.Context, id string, before, after map[string]any) error {
	oldStatus, newStatus := s.recordStatus(before), s.recordStatus(after)
	if newStatus == "" || newStatus == oldStatus {
		return nil
	}
	eventType, ok := s.cfg.StatusEvents[newStatus]
	if !ok {
		eventType = events.EntityStatusChanged
	}
	row := maps.Clone(before)
	if row == nil {
		row = make(map[string]any, len(after))
	}
	maps.Copy(row, after)
	tenantID, companyID := s.recordScope(ctx, row)
	return s.publishEvent(rulehooks.WithBefore(ctx, before), eventType, tenantID, companyID, id,
		events.MarkRecordChange(row, events.RecordUpdated, oldStatus, newStatus))
}

// recordEventPublisher is what the package-level publishers need from an
// entity's registered service; CRUDService and the services embedding it
// provide it.
type recordEventPublisher interface {
	publishRecordCreated(ctx context.Context, id string, row map[string]any) error
	publishRecordUpdated(ctx context.Context, id string, before, after map[string]any) error
	publishRecordDeleted(ctx context.Context, id string, before map[string]any) error
	publishStatusChange(ctx context.Context, id string, before, after map[string]any) error
	publishEvent(ctx context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) error
	recordScope(ctx context.Context, row map[string]any) (string, string)
}

// registeredPublisher is the service of an entity, or the generic one of a
// record type whose module writes it without a service. A write must never go
// unannounced because of how its module is built.
func registeredPublisher(entityName string) recordEventPublisher {
	registry := DefaultRegistry()
	if p, ok := registry.Get(entityName).(recordEventPublisher); ok {
		return p
	}
	outbox := registry.Outbox()
	if outbox == nil {
		return nil
	}
	return &CRUDService{cfg: EntityConfigFor(entityName, "generic"), outbox: outbox}
}

// PublishStatusChange publishes, in ctx's transaction, the status move of a
// record a module wrote through the raw CRUD port or SQL of its own, exactly as
// an update through the entity's service would: its StatusEvents entry for the
// new status, else entity.status_changed, marked as the write's record change.
// before is the stored row, after the row as written (or the patch). It does
// nothing when the status did not move.
func PublishStatusChange(ctx context.Context, entityName, id string, before, after map[string]any) error {
	return announce(ctx, entityName, func(p recordEventPublisher) error {
		return p.publishStatusChange(ctx, id, before, after)
	})
}

// PublishCreated publishes the creation of a record a module inserted through
// the raw CRUD port or SQL of its own, as a create through the entity's service
// would.
func PublishCreated(ctx context.Context, entityName, id string, row map[string]any) error {
	return announce(ctx, entityName, func(p recordEventPublisher) error {
		return p.publishRecordCreated(ctx, id, row)
	})
}

// PublishUpdated publishes a change a module wrote itself that may or may not
// move the status, as an update through the entity's service would. before is
// the stored row, changed what was written on it.
func PublishUpdated(ctx context.Context, entityName, id string, before, changed map[string]any) error {
	return announce(ctx, entityName, func(p recordEventPublisher) error {
		after := maps.Clone(before)
		if after == nil {
			after = make(map[string]any, len(changed))
		}
		maps.Copy(after, changed)
		return p.publishRecordUpdated(ctx, id, before, after)
	})
}

// PublishDeleted publishes the delete of a record a module removed itself.
// before is the row as it was.
func PublishDeleted(ctx context.Context, entityName, id string, before map[string]any) error {
	return announce(ctx, entityName, func(p recordEventPublisher) error {
		return p.publishRecordDeleted(ctx, id, before)
	})
}

func announce(ctx context.Context, entityName string, publish func(recordEventPublisher) error) error {
	if p := registeredPublisher(entityName); p != nil {
		return publish(p)
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "crud.record_event.no_outbox",
		slog.String("entity", entityName),
		slog.String(logging.FieldFailureReason, "registry_has_no_outbox"),
	)
	return nil
}
