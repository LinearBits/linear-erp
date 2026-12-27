//go:build integration

package app

import (
	"fmt"
	"net/http"
	"testing"
)

// Somebody opens a customer and starts a workflow for that customer. The run is
// about them, its condition and its texts read them without a step that looks
// them up, and the page of the customer lists the run.
func TestFlowsStartedByHand(t *testing.T) {
	c := newFlowCompany(t, 2)
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := c.automation("/workflows")
	made := c.must("save a workflow", c.ask(http.MethodPost, c.first, path, map[string]any{
		"name": "Call a big account", "enabled": true,
		"nodes": []map[string]any{
			{"id": "start", "name": "By hand", "type": "receive-scheduled-trigger", "x": 80, "y": 160, "inputs": []map[string]any{input("scheduleExpression", "manual-execution")}},
			{"id": "big", "name": "A big account?", "type": "erp-condition", "x": 420, "y": 160, "inputs": []map[string]any{input("cel_expression", "credit_limit > 100.0")}},
			{"id": "note", "name": "Leave a note", "type": "erp-update-entity", "x": 760, "y": 160, "inputs": []map[string]any{
				input("entityType", "Customer"), input("entityId", "{{entity.id}}"),
				input("data", map[string]any{"notes": "Call {{entity.name}} about {{entity.credit_limit}}"}),
			}},
		},
		"edges": []map[string]any{
			{"id": "e1", "source": "start", "target": "big"},
			{"id": "e2", "source": "big", "target": "note", "sourceOutput": "true"},
		},
	}), http.StatusCreated)
	id := fmt.Sprint(made.data["id"])
	c.must("publish it", c.ask(http.MethodPost, c.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)

	start := func(who *flowCompany, customer any) answer {
		return who.do(who.second, "executeWorkflow", map[string]any{
			"tenant_id": c.tenantID, "company_id": c.companyID, "workflow_id": id, "entity_type": "Customer", "entity_id": customer,
		})
	}
	customer := func(name string, limit float64) any {
		return c.must("a customer", c.create(c.first, "Customer", map[string]any{"full_name": name, "credit_limit": limit}), http.StatusCreated).data["id"]
	}
	finished := func(customer any) int {
		return c.count("workflow_executions WHERE workflow_id = $1 AND entity_type = 'Customer' AND entity_id = $2 AND status = 'completed'", id, customer)
	}

	big, small := customer("Nile Traders", 500), customer("Corner Kiosk", 50)
	for _, who := range []any{big, small} {
		c.must("start it", start(c, who), http.StatusOK)
	}
	c.soon("both runs end, each about its customer", func() bool { return finished(big) == 1 && finished(small) == 1 })
	if notes := c.read("Customer", big)["notes"]; notes != "Call Nile Traders about 500" {
		t.Errorf("the note says %q", notes)
	}
	if notes := c.read("Customer", small)["notes"]; notes != nil && notes != "" {
		t.Errorf("a small account got the note %q", notes)
	}

	c.must("a cashier starts none", start(c.as("cashier"), big), http.StatusForbidden)
	if n := finished(big); n != 1 {
		t.Errorf("%d runs, want the one of the owner", n)
	}
}
