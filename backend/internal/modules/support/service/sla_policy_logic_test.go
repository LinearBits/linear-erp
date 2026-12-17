package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

type stubSLAPolicyRunner struct{ out map[string]any }

func (s *stubSLAPolicyRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != supportSLAPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 3}}, nil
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
