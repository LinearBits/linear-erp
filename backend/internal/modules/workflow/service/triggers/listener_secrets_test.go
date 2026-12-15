package triggers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
)

// hiredEmployee is what the HR CRUD service publishes as employee.hired: the
// employees row with every column, as the repository returned it.
func hiredEmployee() map[string]any {
	return map[string]any{
		"id": "emp-7", "entity_type": "Employee", "entity_name": "Employee", "record_change": "created",
		"full_name": "Salma Adel", "email": "salma@noor.test", "job_title": "Cashier", "employment_status": "active",
		"pos_pin_hash":           "$2a$10$PINHASHVALUE",
		"badge_id":               "BADGE-SECRET-77",
		"social_security_number": "SSN-29801011234567",
		"bank_account_number":    "EG380019000500000000263180002",
		"tax_id":                 "TAX-EMP-555",
		"salary":                 9500.25,
		"hourly_rate":            61.75,
		"password_hash":          "$argon2id$PWHASH",
		"invitation_token":       "INVITE-TOKEN-1",
	}
}

var hiredEmployeeSecrets = []string{
	"pos_pin_hash", "PINHASHVALUE", "badge_id", "BADGE-SECRET-77", "social_security_number", "SSN-2980",
	"bank_account_number", "EG380019", "tax_id", "TAX-EMP-555", "salary", "9500.25", "hourly_rate", "61.75",
	"password_hash", "PWHASH", "invitation_token", "INVITE-TOKEN-1",
}

func assertNoSecrets(t *testing.T, where string, v any) {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range hiredEmployeeSecrets {
		if strings.Contains(string(encoded), s) {
			t.Errorf("%s holds %q: %s", where, s, encoded)
		}
	}
}

// A record event reaches a workflow without the record's secrets: not in the
// trigger the queue persists as the run's input, nor in what the trigger step
// hands to every node after it (webhooks, emails, run logs).
func TestEventListener_EmployeeHiredCarriesNoSecrets(t *testing.T) {
	runner := &actorRunner{fixedTriggers: triggersOn(events.EmployeeHired, "wf-onboard")}
	bus := events.NewBus()
	el := NewEventListener(runner, bus).WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
	el.Start(context.Background())
	defer el.Stop()

	row := hiredEmployee()
	bus.Publish(context.Background(), events.Event{
		Type: events.EmployeeHired, TenantID: "t1", CompanyID: "c1", ActorID: "hr-1", EntityID: "emp-7", Payload: row,
	})
	_, trigger := runner.waitForRun(t)

	assertNoSecrets(t, "queued trigger", trigger)
	for _, key := range []string{"full_name", "email", "job_title", "employment_status", "record_change"} {
		if trigger.Payload[key] != row[key] {
			t.Errorf("payload[%s] = %v, want %v", key, trigger.Payload[key], row[key])
		}
	}
	if trigger.Payload[PayloadName] != "Salma Adel" || trigger.Payload[PayloadEntityID] != "emp-7" {
		t.Errorf("payload lost its standard keys: %v", trigger.Payload)
	}

	result, err := erp.ReceiveERPEventNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: nodes.Env{ERPTrigger: &trigger},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertNoSecrets(t, "trigger step outputs", result.Outputs)
	if result.Outputs["entityType"] != "Employee" {
		t.Errorf("entityType = %v, want Employee", result.Outputs["entityType"])
	}
}

// A test run's sample event goes through the same redaction.
func TestTriggerPayload_RedactsEveryCaller(t *testing.T) {
	assertNoSecrets(t, "trigger payload", TriggerPayload(events.Event{Type: events.EmployeeHired, EntityID: "emp-7", Payload: hiredEmployee()}))
	updated := hiredEmployee()
	updated["record_change"], updated["new_status"] = "updated", "terminated"
	assertNoSecrets(t, "status-change payload", TriggerPayload(events.Event{Type: events.EmployeeTerminated, EntityID: "emp-7", Payload: updated}))
}
