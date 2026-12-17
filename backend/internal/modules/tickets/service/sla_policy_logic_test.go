package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubTicketSLAPolicyRunner struct {
	fn func(map[string]any) map[string]any
}

func (s *stubTicketSLAPolicyRunner) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != ticketSLAPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.fn(in), Trace: map[string]any{"source": "company", "revision": 2}}, nil
}
func (*stubTicketSLAPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubTicketSLAPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestTicketSLAPolicy_CustomerTierUpdateAndEscalate(t *testing.T) {
	exec := &stubTicketSLAPolicyRunner{fn: func(in map[string]any) map[string]any {
		if in["priority"] == "urgent" {
			return map[string]any{"first_response_hours": 1.0, "resolution_hours": 4.0, "escalation_role": "company_admin"}
		}
		if in["customer_tier"] == "vip" {
			return map[string]any{"first_response_hours": 2.0, "resolution_hours": 12.0, "escalation_role": "supervisor"}
		}
		return map[string]any{"first_response_hours": 24.0, "resolution_hours": 72.0, "escalation_role": "supervisor"}
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{"id": "cust-vip", "loyalty_tier": "vip"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))

	doc := map[string]any{"priority": "normal", "customer_id": "cust-vip", "opened_at": "2026-12-16T10:00:00Z", "status": "open"}
	if err := svc.OpenedAtBeforeCreate(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	sla := doc["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)
	if sla["first_response_hours"] != 2.0 || sla["resolution_hours"] != 12.0 {
		t.Fatalf("VIP lookup SLA = %+v", sla)
	}
	if decisions := logicinvoke.DecisionsFromPayload(doc["raw_payload"]); len(decisions) != 1 || decisions[0].Key != ticketSLAPolicyLogicKey {
		t.Fatalf("unexpected decisions: %+v", decisions)
	}

	// Updating priority on an active ticket via BeforeUpdate refreshes SLA targets.
	doc["priority"] = "urgent"
	if err := svc.OpenedAtBeforeUpdate(context.Background(), "t-1", doc); err != nil {
		t.Fatal(err)
	}
	sla = doc["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)
	if sla["first_response_hours"] != 1.0 || sla["resolution_hours"] != 4.0 || sla["escalation_role"] != "company_admin" {
		t.Fatalf("updated urgent SLA = %+v", sla)
	}
}
