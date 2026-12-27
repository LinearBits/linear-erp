package crud

import (
	"context"
	"reflect"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type storedRowCRUDPort struct {
	plugincaps.CRUDPort
	row     map[string]any
	updates []map[string]any
}

func (p *storedRowCRUDPort) Get(context.Context, string, string) (map[string]any, error) {
	if p.row == nil {
		return nil, nil
	}
	out := map[string]any{}
	for k, v := range p.row {
		out[k] = v
	}
	return out, nil
}

func (p *storedRowCRUDPort) Update(_ context.Context, _ string, _ string, data map[string]any) (map[string]any, error) {
	p.updates = append(p.updates, data)
	out := map[string]any{}
	for k, v := range p.row {
		out[k] = v
	}
	for k, v := range data {
		out[k] = v
	}
	return out, nil
}

func approveFromSubmitted(_ context.Context, data map[string]any) error {
	if data["status"] != "submitted" {
		return apperr.Validation("only submitted timesheets can be approved")
	}
	data["status"] = "approved"
	return nil
}

func timesheetApproval(port plugincaps.CRUDPort) ApplyActionConfig {
	return ApplyActionConfig{
		EntityName: "Timesheet",
		CRUD:       port,
		Actions:    map[string]ActionFunc{"approve": approveFromSubmitted},
	}
}

func TestApplyEntityAction_transitionsStoredRow(t *testing.T) {
	port := &storedRowCRUDPort{row: map[string]any{"id": "ts-1", "status": "draft"}}
	if _, err := ApplyEntityAction(context.Background(), timesheetApproval(port), "ts-1", "approve"); err == nil {
		t.Fatal("approved a draft timesheet")
	}
	if len(port.updates) != 0 {
		t.Fatalf("persisted despite rejected transition: %#v", port.updates)
	}
}

func TestApplyEntityAction_persistsOnlyChangedFields(t *testing.T) {
	port := &storedRowCRUDPort{row: map[string]any{"id": "ts-1", "status": "submitted", "total": 10.0, "created_by": "u1"}}
	out, err := ApplyEntityAction(context.Background(), timesheetApproval(port), "ts-1", "approve")
	if err != nil {
		t.Fatal(err)
	}
	if len(port.updates) != 1 || len(port.updates[0]) != 1 || port.updates[0]["status"] != "approved" {
		t.Fatalf("updates = %#v", port.updates)
	}
	if out["status"] != "approved" || out["created_by"] != "u1" {
		t.Fatalf("out = %#v", out)
	}
}

func TestApplyEntityAction_requiresID(t *testing.T) {
	port := &storedRowCRUDPort{row: map[string]any{"id": "ts-1", "status": "submitted"}}
	_, err := ApplyEntityAction(context.Background(), timesheetApproval(port), " ", "approve")
	if err == nil || !strings.Contains(err.Error(), "id is required") {
		t.Fatalf("got %v", err)
	}
}

func TestApplyEntityAction_missingRow(t *testing.T) {
	_, err := ApplyEntityAction(context.Background(), timesheetApproval(&storedRowCRUDPort{}), "ts-9", "approve")
	if !apperr.IsNotFound(err) {
		t.Fatalf("got %v, want not found", err)
	}
}

func TestApplyEntityAction_failsClosedWithoutPersistence(t *testing.T) {
	previous := DefaultRegistry()
	SetDefaultRegistryForTest(NewServiceRegistry())
	t.Cleanup(func() { SetDefaultRegistryForTest(previous) })

	called := false
	_, err := ApplyEntityAction(context.Background(), ApplyActionConfig{
		EntityName: "PurchaseOrder",
		Actions: map[string]ActionFunc{
			"approve": func(context.Context, map[string]any) error {
				called = true
				return nil
			},
		},
	}, "po-1", "approve")
	if apperr.HTTPStatus(err) != 500 {
		t.Fatalf("expected an internal error for an entity without a CRUD service, got %v", err)
	}
	if called {
		t.Fatal("action ran without a CRUD service")
	}
}

func TestApplyEntityAction_invalidAction(t *testing.T) {
	port := &storedRowCRUDPort{row: map[string]any{"id": "sh-1", "status": "pending"}}
	_, err := ApplyEntityAction(context.Background(), ApplyActionConfig{
		EntityName: "Shipment",
		CRUD:       port,
		Actions: map[string]ActionFunc{
			"deliver":  func(context.Context, map[string]any) error { return nil },
			"dispatch": func(context.Context, map[string]any) error { return nil },
		},
	}, "sh-1", "nope")
	if err == nil || !strings.Contains(err.Error(), "action must be one of: deliver, dispatch") {
		t.Fatalf("got %v", err)
	}
}

// An action that writes into an object of the row, raw_payload most often,
// changes the row as much as one that replaces it.
func TestApplyEntityAction_savesWhatChangedInsideAnObject(t *testing.T) {
	stored := map[string]any{"id": "ts-1", "status": "submitted", "raw_payload": map[string]any{
		"note": "first", "days": []any{map[string]any{"hours": 8.0}},
	}}
	port := &storedRowCRUDPort{row: stored}
	cfg := timesheetApproval(port)
	cfg.Actions["approve"] = func(_ context.Context, data map[string]any) error {
		payload := data["raw_payload"].(map[string]any)
		payload["note"] = "second"
		payload["days"].([]any)[0].(map[string]any)["hours"] = 9.0
		return nil
	}
	if _, err := ApplyEntityAction(context.Background(), cfg, "ts-1", "approve"); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"raw_payload": map[string]any{"note": "second", "days": []any{map[string]any{"hours": 9.0}}}}
	if len(port.updates) != 1 || !reflect.DeepEqual(port.updates[0], want) {
		t.Fatalf("saved %v, want %v", port.updates, want)
	}
	if was := stored["raw_payload"].(map[string]any); was["note"] != "first" || was["days"].([]any)[0].(map[string]any)["hours"] != 8.0 {
		t.Fatalf("the action wrote into the stored row: %v", was)
	}
}
