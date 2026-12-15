package workflowsvc

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestRunEntity(t *testing.T) {
	cases := []struct {
		name           string
		env            nodes.Env
		wantType, want string
	}{
		{"event names the type", nodes.Env{ERPTrigger: &nodes.ERPTriggerData{EventType: "stock.low", EntityID: " p-1 "}}, "Product", "p-1"},
		{"payload names the type of a generic event", nodes.Env{ERPTrigger: &nodes.ERPTriggerData{EventType: "record.created", EntityID: "r-1",
			Payload: map[string]any{"entity_type": "Vendor"}}}, "Vendor", "r-1"},
		{"event about no record", nodes.Env{ERPTrigger: &nodes.ERPTriggerData{EventType: "auth.login.failed", EntityID: "u-1"}}, "", ""},
		{"manual run from a record", nodes.Env{Parameters: map[string]any{"entityType": "SalesOrder", "entityId": "so-1"}}, "SalesOrder", "so-1"},
		{"manual run from a record type", nodes.Env{Parameters: map[string]any{"entityType": "SalesOrder"}}, "SalesOrder", ""},
		{"an id without a type names nothing", nodes.Env{Parameters: map[string]any{"entityId": "so-1"}}, "", ""},
		{"plain run", nodes.Env{}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotType, got := runEntity(tc.env, nil)
			if gotType != tc.wantType || got != tc.want {
				t.Fatalf("runEntity = %q %q, want %q %q", gotType, got, tc.wantType, tc.want)
			}
		})
	}
}

// A generic record trigger limited to one record type names that type, as
// written on the trigger, over the payload's spelling.
func TestRunEntityGenericTrigger(t *testing.T) {
	graph := []wftypes.Node{{Type: "receive-erp-event", Inputs: []wftypes.Parameter{
		{Name: "eventName", Value: "entity.status_changed"}, {Name: "entityType", Value: " Product "}}}}
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{EventType: "entity.status_changed", EntityID: "p-2",
		Payload: map[string]any{"entity_type": "product"}}}
	if gotType, got := runEntity(env, graph); gotType != "Product" || got != "p-2" {
		t.Fatalf("runEntity = %q %q, want Product p-2", gotType, got)
	}
	// A queued run carries the trigger's record type in its trigger data.
	queued := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{EventType: "entity.updated", EntityID: "p-3", EntityType: "Product",
		Payload: map[string]any{"entity_type": "product"}}}
	if gotType, _ := runEntity(queued, nil); gotType != "Product" {
		t.Fatalf("runEntity of queued trigger = %q, want Product", gotType)
	}
	// A trigger for any record falls back to the payload.
	if gotType, _ := runEntity(env, nil); gotType != "product" {
		t.Fatalf("runEntity without a trigger type = %q, want product", gotType)
	}
}
