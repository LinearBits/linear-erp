package triggers

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const triggerKeyPrefix = "trigger:"

// NormalizeTriggerKey returns the canonical trigger key from a CapWorkflow request.
func NormalizeTriggerKey(workflowID, trigger string) string {
	if k := strings.TrimSpace(trigger); k != "" {
		return k
	}
	id := strings.TrimSpace(workflowID)
	if strings.HasPrefix(id, triggerKeyPrefix) {
		return strings.TrimSpace(strings.TrimPrefix(id, triggerKeyPrefix))
	}
	return ""
}

// IsTriggerKeyRequest reports whether the request targets a trigger key workflow.
func IsTriggerKeyRequest(workflowID, trigger string) bool {
	if strings.TrimSpace(trigger) != "" {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(workflowID), triggerKeyPrefix)
}

// ERP-event trigger node and its inputs.
const (
	ERPEventNodeType = "receive-erp-event"
	InputEventName   = "eventName"
	InputEntityType  = "entityType"
	InputToStatus    = "toStatus"
)

// EventTrigger is one enabled workflow's ERP-event trigger: the event it
// listens for and the optional record filters.
type EventTrigger struct {
	WorkflowID string
	EventName  string
	// EntityType limits the trigger to events about one record type
	// (Product, PurchaseOrder); empty for any record.
	EntityType string
	// ToStatus limits the trigger to writes that moved the record's status
	// to this value; empty for any.
	ToStatus string
	// CompanyID is the company the workflow belongs to. It scopes the run of
	// a tenant-wide event (one published without a company, such as a refused
	// sign-in), which starts the matching workflows of every company.
	CompanyID string
}

// EventTriggerOf reads a receive-erp-event node's settings. ok is false for
// another node type or an event the catalog does not offer.
func EventTriggerOf(workflowID string, node wftypes.Node) (EventTrigger, bool) {
	if node.Type != ERPEventNodeType {
		return EventTrigger{}, false
	}
	return NewEventTrigger(workflowID, NodeInputValue(node, InputEventName),
		NodeInputValue(node, InputEntityType), NodeInputValue(node, InputToStatus))
}

// NewEventTrigger builds a trigger from its settings; ok is false when the
// event is not one the catalog offers (it would never fire) or the workflow
// has no id.
func NewEventTrigger(workflowID, eventName, entityType, toStatus string) (EventTrigger, bool) {
	resolved := erp.ResolveEventName(eventName)
	if resolved == "" || strings.TrimSpace(workflowID) == "" {
		return EventTrigger{}, false
	}
	return EventTrigger{
		WorkflowID: workflowID,
		EventName:  resolved,
		EntityType: strings.TrimSpace(entityType),
		ToStatus:   strings.TrimSpace(toStatus),
	}, true
}

// EventKeys are the trigger event names an event starts workflows under: its
// own type, and the generic record trigger its record-change mark satisfies
// (events.MarkRecordChange): entity.created for a created record,
// entity.updated for an update, entity.status_changed for an update that moved
// the status, and entity.deleted for a deleted record.
func EventKeys(event events.Event) []string {
	keys := []string{string(event.Type)}
	add := func(t events.Type) {
		if string(t) != keys[0] {
			keys = append(keys, string(t))
		}
	}
	switch change, newStatus := events.RecordChangeOf(event); change {
	case events.RecordCreated:
		add(events.EntityCreated)
	case events.RecordUpdated:
		add(events.EntityUpdated)
		if newStatus != "" {
			add(events.EntityStatusChanged)
		}
	case events.RecordDeleted:
		add(events.EntityDeleted)
	}
	return keys
}

// Accepts reports whether the trigger's record filters let event through.
// The record type is the payload's entity_type (case-insensitive); the
// status is the one the write moved the record to.
func (t EventTrigger) Accepts(event events.Event) bool {
	if t.EntityType != "" {
		entityType, _ := event.Payload[PayloadEntityType].(string)
		if !strings.EqualFold(strings.TrimSpace(entityType), t.EntityType) {
			return false
		}
	}
	if t.ToStatus != "" {
		_, newStatus := events.RecordChangeOf(event)
		if !strings.EqualFold(newStatus, t.ToStatus) {
			return false
		}
	}
	return true
}

// NodeInputValue reads a named static input value from a workflow node.
func NodeInputValue(node wftypes.Node, name string) string {
	for _, p := range node.Inputs {
		if p.Name == name {
			if s, ok := p.Value.(string); ok {
				return s
			}
		}
	}
	return ""
}
