package erp

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func notify(t *testing.T, env nodes.Env, inputs map[string]any) (map[string]any, nodes.NodeResult) {
	t.Helper()
	stub, _ := env.CRUD.(*stubCRUD)
	if stub == nil {
		stub = &stubCRUD{}
		env.CRUD = stub
	}
	base := map[string]any{"title": "Heads up", "message": "Look at this record", "userId": "u1"}
	for k, v := range inputs {
		base[k] = v
	}
	res, err := SendNotificationNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: base})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if stub.created == nil {
		return nil, res
	}
	return stub.created["data"].(map[string]any), res
}

// A notification about an event's record names the record, so the inbox files
// it under the record and opens the record's page.
func TestSendNotificationNamesTheEventRecord(t *testing.T) {
	trigger := &nodes.ERPTriggerData{EventType: "invoice.created", EntityID: "inv-7", Payload: map[string]any{"entity_type": "Invoice", "invoice_number": "INV-0007"}}
	row, res := notify(t, nodes.Env{ERPTrigger: trigger}, nil)
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if row["entity_type"] != "Invoice" || row["entity_id"] != "inv-7" || row["entity_name"] != "INV-0007" {
		t.Fatalf("record fields = %#v", row)
	}
	if _, ok := row["action_url"]; ok {
		t.Fatalf("no actionUrl given, yet action_url written: %#v", row)
	}
}

// "Run for this record" starts a run with the record in its parameters: the
// notification is about that record, named from the record itself.
func TestSendNotificationNamesTheRecordARunWasStartedFrom(t *testing.T) {
	stub := &stubCRUD{getRecord: map[string]any{"id": "rfq-3", "title": "Office chairs", "rfq_number": "RFQ-0003"}}
	params := map[string]any{"entityType": "RFQ", "entityId": "rfq-3"}
	row, res := notify(t, nodes.Env{CRUD: stub, Parameters: params}, nil)
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if row["entity_type"] != "RFQ" || row["entity_id"] != "rfq-3" || row["entity_name"] != "Office chairs" {
		t.Fatalf("record fields = %#v", row)
	}
	if stub.gotEntity != "RFQ" {
		t.Fatalf("the record was read as %q", stub.gotEntity)
	}

	// A run about nothing (a schedule, a plain manual run) writes no record fields.
	row, _ = notify(t, nodes.Env{Parameters: map[string]any{"entityType": "  "}}, nil)
	for _, key := range []string{"entity_type", "entity_id", "entity_name"} {
		if _, ok := row[key]; ok {
			t.Fatalf("%s written for a run about no record: %#v", key, row)
		}
	}
}

// The record a run was started from may not be readable by the run (or not
// be a CRUD record at all): the notification still names its type and id.
func TestSendNotificationKeepsTheRecordWhenItCannotBeRead(t *testing.T) {
	stub := &stubCRUD{listFn: nil}
	stub.getRecord = map[string]any{} // a record with no name field
	row, res := notify(t, nodes.Env{CRUD: stub, Parameters: map[string]any{"entityType": "PosDevice", "entityId": "dev-1"}}, nil)
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if row["entity_type"] != "PosDevice" || row["entity_id"] != "dev-1" {
		t.Fatalf("record fields = %#v", row)
	}
	if _, ok := row["entity_name"]; ok {
		t.Fatalf("a nameless record got a name: %#v", row)
	}
}

// actionUrl is where the notification opens; only a page inside the app is accepted.
func TestSendNotificationActionURL(t *testing.T) {
	row, res := notify(t, nodes.Env{}, map[string]any{"actionUrl": " /purchasing/rfqs?id=rfq-3 "})
	if res.Error != "" || row["action_url"] != "/purchasing/rfqs?id=rfq-3" {
		t.Fatalf("action_url = %#v (error %q)", row["action_url"], res.Error)
	}
	for _, bad := range []string{"https://evil.example/x", "//evil.example", "purchasing/rfqs"} {
		row, res := notify(t, nodes.Env{}, map[string]any{"actionUrl": bad})
		if row != nil || !strings.Contains(res.Error, "actionUrl") {
			t.Fatalf("%q: accepted (row %#v, error %q)", bad, row, res.Error)
		}
	}
}
