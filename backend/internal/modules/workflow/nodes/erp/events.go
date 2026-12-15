package erp

import (
	"maps"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type ReceiveERPEventNode struct{}

var receiveERPEventType = nodes.NodeType{
	ID: "receive-erp-event", Name: "ERP Event Trigger", Type: "receive-erp-event",
	Category:    nodes.CategoryTrigger,
	Description: "Triggers when a domain event occurs in the ERP (e.g. sale.created, stock.low), or when any record is created, updated or changes status.",
	Icon:        "zap", Tags: []string{"ERP", "Trigger", "Event"},
	Inputs: []nodes.Parameter{
		{Name: "eventName", Type: "string", Description: "Event to listen for (e.g. sale.created, entity.status_changed)", Required: true},
		{Name: "entityType", Type: "string", Description: "Only events about this record type (e.g. Product). Empty for any record."},
		{Name: "toStatus", Type: "string", Description: "Only when the record's status became this value (e.g. approved). Empty for any change."},
	},
	Outputs: []nodes.Parameter{
		{Name: "eventType", Type: "string", Description: "Canonical event type"},
		{Name: "payload", Type: "json", Description: "Event payload"},
		{Name: "tenantId", Type: "string", Description: "Tenant ID"},
		{Name: "companyId", Type: "string", Description: "Company ID"},
		{Name: "entityId", Type: "string", Description: "Related entity ID"},
		{Name: "entityType", Type: "string", Description: "Entity type of the related record when the event names one (e.g. PurchaseOrder for an order event)"},
		{Name: "actorId", Type: "string", Description: "User who triggered the event"},
		{Name: "actorEmail", Type: "string", Description: "Email of the user who triggered the event"},
		{Name: "actorName", Type: "string", Description: "Full name of the user who triggered the event"},
		{Name: "tenantName", Type: "string", Description: "Workspace name"},
		{Name: "timestamp", Type: "string", Description: "Event timestamp (RFC3339)"},
	},
	ConfigSchema: inputOptions(map[string][]string{"eventName": slices.Sorted(maps.Keys(KnownEvents))}),
}

func erpTrigger(nc nodes.NodeContext) *nodes.ERPTriggerData {
	if env, ok := nc.Env.(nodes.Env); ok {
		return env.ERPTrigger
	}
	return nil
}

func (ReceiveERPEventNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	if td := erpTrigger(nc); td != nil {
		payload := td.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		return nodes.NodeResult{Outputs: map[string]any{
			"eventType":  td.EventType,
			"payload":    payload,
			"tenantId":   td.TenantID,
			"companyId":  td.CompanyID,
			"entityId":   td.EntityID,
			"entityType": nodes.CoerceString(payload["entity_type"]),
			"actorId":    td.ActorID,
			"actorEmail": td.ActorEmail,
			"actorName":  td.ActorName,
			"tenantName": td.TenantName,
			"timestamp":  td.Timestamp,
		}}, nil
	}
	// A manual run has no event: empty outputs let downstream nodes be tried out.
	return nodes.NodeResult{Outputs: map[string]any{
		"eventType": "", "payload": map[string]any{},
		"tenantId": "", "companyId": "", "entityId": "", "entityType": "", "actorId": "",
		"actorEmail": "", "actorName": "", "tenantName": "", "timestamp": "",
	}}, nil
}
