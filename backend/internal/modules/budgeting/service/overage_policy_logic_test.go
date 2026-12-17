package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubBudgetPolicyRunner struct {
	out    map[string]any
	inputs []map[string]any
}

func (s *stubBudgetPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != budgetingOveragePolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 2}}, nil
}
func (*stubBudgetPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubBudgetPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestResolveBudgetOveragePolicy(t *testing.T) {
	exec := &stubBudgetPolicyRunner{out: map[string]any{"action": "block", "warning_ratio": 0.75}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	got := resolveBudgetOveragePolicy(context.Background(), "purchase_order", 1000, 800, 300, false)
	if !got.usedLogic || got.action != "block" || got.warningRatio != 0.75 {
		t.Fatalf("got %+v, want usedLogic=true action=block warningRatio=0.75", got)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["utilization_pct"] != 110.0 {
		t.Fatalf("unexpected input: %+v", exec.inputs)
	}
}

func TestCheckBudget_RespectsPolicyAllowWarnBlockAndPreOverrunBlock(t *testing.T) {
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	line := budgetLine{ID: "bl1", BudgetID: "b1", Name: "Ops", Amount: 1000, PeriodStart: jan, PeriodEnd: dec}
	defaults := defaultBudgetAccounts{Inventory: "inv"}
	req := plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocPurchaseOrder,
		DocumentID: "po-1", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 200,
	}

	// 1. Policy "allow" waives an overrun even when company hard-stop mode is "block".
	exec := &stubBudgetPolicyRunner{out: map[string]any{"action": "allow", "warning_ratio": 0.8}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	var alerts []budgetAlert
	res, err := checkBudget(context.Background(), &fakeBudgetStore{mode: "block", defaults: defaults, lines: []budgetLine{line}, pos: 900}, req, func(a budgetAlert) {
		alerts = append(alerts, a)
	})
	if err != nil {
		t.Fatalf("allow policy must override block mode, got err=%v", err)
	}
	if !res.OverBudget || len(res.Warnings) != 0 || len(alerts) != 0 {
		t.Fatalf("unexpected result/alerts for allow waiver: res=%+v alerts=%+v", res, alerts)
	}

	// 2. Policy "warn" keeps document unblocked even in hard-stop mode.
	exec.out = map[string]any{"action": "warn", "warning_ratio": 0.8}
	alerts = nil
	res, err = checkBudget(context.Background(), &fakeBudgetStore{mode: "block", defaults: defaults, lines: []budgetLine{line}, pos: 900}, req, func(a budgetAlert) {
		alerts = append(alerts, a)
	})
	if err != nil {
		t.Fatalf("warn policy must not block, got err=%v", err)
	}
	if !res.OverBudget || len(res.Warnings) != 1 || len(alerts) != 1 {
		t.Fatalf("unexpected result/alerts for warn policy: res=%+v alerts=%+v", res, alerts)
	}

	// 3. Pre-overrun "block" fires even when committed spend had already crossed the warning threshold (850 -> 920 / 1000).
	exec.out = map[string]any{"action": "block", "warning_ratio": 0.8}
	subOverReq := req
	subOverReq.Amount = 70
	res, err = checkBudget(context.Background(), &fakeBudgetStore{mode: "warn", defaults: defaults, lines: []budgetLine{line}, pos: 850}, subOverReq, noAlerts)
	if err == nil || !res.OverBudget || len(res.Warnings) != 1 {
		t.Fatalf("expected pre-overrun block when committed >= warnAt, got res=%+v err=%v", res, err)
	}
}
