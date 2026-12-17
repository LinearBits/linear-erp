package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubOvertimePolicyRunner struct {
	out    map[string]any
	inputs []map[string]any
}

func (s *stubOvertimePolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != timesheetsOvertimePolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubOvertimePolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubOvertimePolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateTimesheetOvertimePolicy(t *testing.T) {
	exec := &stubOvertimePolicyRunner{out: map[string]any{"allowed": false, "reason": "max_hours_exceeded"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluateTimesheetOvertimePolicy(context.Background(), map[string]any{"total_hours": 80.0}); err == nil || !strings.Contains(err.Error(), "max hours exceeded") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "overtime_threshold_hours": 40.0, "overtime_multiplier": 1.5, "requires_approval": true}
	res, err := evaluateTimesheetOvertimePolicy(context.Background(), map[string]any{"total_hours": 45.0})
	if err != nil || !res.usedLogic || res.overtimeMultiplier != 1.5 || !res.requiresApproval {
		t.Fatalf("got res=%+v err=%v", res, err)
	}

	// End-to-end SubmitTimesheet sums entry hours when total_hours is unset and records overtime_policy in raw_payload.
	exec.inputs = nil
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TimesheetEntry", map[string]any{"id": "e1", "timesheet_id": "ts-1", "hours": 25.0})
	repo.Seed("TimesheetEntry", map[string]any{"id": "e2", "timesheet_id": "ts-1", "hours": 20.0})
	svc := New(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	tsData := map[string]any{"id": "ts-1", "status": "draft", "name": "Week 1"}
	if err := svc.SubmitTimesheet(ctx, tsData); err != nil {
		t.Fatalf("SubmitTimesheet: %v", err)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["weekly_hours"] != 45.0 {
		t.Fatalf("expected weekly_hours=45.0 from entries, got %+v", exec.inputs)
	}
	raw, _ := tsData["raw_payload"].(map[string]any)
	pol, _ := raw["overtime_policy"].(map[string]any)
	if pol["overtime_multiplier"] != 1.5 || pol["requires_approval"] != true {
		t.Fatalf("expected overtime_policy persisted in raw_payload, got %#v", tsData["raw_payload"])
	}
}
