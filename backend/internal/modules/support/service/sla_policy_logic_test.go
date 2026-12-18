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

type stubSLAPolicyRunner struct {
	out    map[string]any
	fn     func(map[string]any) map[string]any
	inputs []map[string]any
}

func (s *stubSLAPolicyRunner) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != supportSLAPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, in)
	out := s.out
	if s.fn != nil {
		out = s.fn(in)
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": "company", "revision": 3}}, nil
}
func (*stubSLAPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubSLAPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestApplySupportSLAPolicy(t *testing.T) {
	exec := &stubSLAPolicyRunner{out: map[string]any{
		"first_response_hours": 1.0,
		"resolution_hours":     4.0,
		"escalation_role":      "company_admin",
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	data := map[string]any{"priority": "urgent", "opened_at": "2026-12-16T10:00:00Z"}
	applySupportSLAPolicy(context.Background(), data)
	raw, _ := data["raw_payload"].(map[string]any)
	sla, _ := raw["sla_policy"].(map[string]any)
	if sla["first_response_hours"] != 1.0 || sla["resolution_hours"] != 4.0 || sla["escalation_role"] != "company_admin" {
		t.Fatalf("unexpected sla_policy: %+v", sla)
	}
	if decisions := logicinvoke.DecisionsFromPayload(data["raw_payload"]); len(decisions) != 1 || decisions[0].Key != supportSLAPolicyLogicKey {
		t.Fatalf("unexpected decisions: %+v", decisions)
	}
}

func TestSupportSLAPolicy_CustomerTierUpdateAndEscalate(t *testing.T) {
	exec := &stubSLAPolicyRunner{fn: func(in map[string]any) map[string]any {
		if in["priority"] == "high" {
			return map[string]any{"first_response_hours": 4.0, "resolution_hours": 24.0, "escalation_role": "supervisor"}
		}
		if in["customer_tier"] == "vip" {
			return map[string]any{"first_response_hours": 2.0, "resolution_hours": 12.0, "escalation_role": "supervisor"}
		}
		return map[string]any{"first_response_hours": 24.0, "resolution_hours": 72.0, "escalation_role": "supervisor"}
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{"id": "cust-vip", "loyalty_tier": "VIP"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))

	doc := map[string]any{"priority": "normal", "customer_id": "cust-vip", "opened_at": "2026-12-16T10:00:00Z", "status": "open"}
	if err := svc.OpenedAtBeforeCreate(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	raw, _ := doc["raw_payload"].(map[string]any)
	sla, _ := raw["sla_policy"].(map[string]any)
	if sla["first_response_hours"] != 2.0 || sla["resolution_hours"] != 12.0 || sla["resolution_due_at"] != "2026-12-16T22:00:00Z" {
		t.Fatalf("VIP lookup SLA = %+v", sla)
	}

	// Escalation preserves unrelated sla_policy metadata while refreshing targets.
	doc["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)["custom_note"] = "keep-me"
	// Priority escalation recalculates targets from original opened_at.
	if err := svc.EscalateSupportCase(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	raw, _ = doc["raw_payload"].(map[string]any)
	sla, _ = raw["sla_policy"].(map[string]any)
	if doc["priority"] != "high" || sla["first_response_hours"] != 4.0 || sla["resolution_hours"] != 24.0 || sla["custom_note"] != "keep-me" {
		t.Fatalf("escalated SLA = priority %v, %+v", doc["priority"], sla)
	}

	// Closed/resolved cases freeze their stored SLA even on BeforeUpdate.
	doc["status"] = "resolved"
	doc["priority"] = "normal"
	if err := svc.OpenedAtBeforeUpdate(context.Background(), "c-1", doc); err != nil {
		t.Fatal(err)
	}
	sla = doc["raw_payload"].(map[string]any)["sla_policy"].(map[string]any)
	if sla["resolution_hours"] != 24.0 {
		t.Fatalf("resolved case SLA should remain frozen at 24.0, got %+v", sla)
	}
}
