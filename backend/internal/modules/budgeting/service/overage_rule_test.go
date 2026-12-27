package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// companyBudgetRule is a budgeting.overage_policy rule the company published
// itself.
type companyBudgetRule struct{ stubBudgetPolicyRunner }

func (*companyBudgetRule) Own(_ context.Context, key string) (bool, error) {
	return key == budgetingOveragePolicyLogicKey, nil
}

// platformBudgetRule answers as the platform's example table does.
type platformBudgetRule struct{ out map[string]any }

func (p *platformBudgetRule) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: p.out, Trace: map[string]any{"source": "platform"}}, nil
}
func (*platformBudgetRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*platformBudgetRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

type budgetApprover struct {
	authztest.DenyAll
	may bool
}

func (a budgetApprover) CheckPermission(_ context.Context, resource, action string) error {
	if a.may && resource == "budget" && action == "approve" {
		return nil
	}
	return errors.New("not permitted")
}

func ruledBudgetService(t *testing.T, mode string, used float64, mayApprove bool) (*Service, *fakeOutbox, *fakeBudgetStore) {
	t.Helper()
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, budgetApprover{may: mayApprove})
	outbox := &fakeOutbox{}
	store := &fakeBudgetStore{
		mode: mode, defaults: defaultBudgetAccounts{Expense: "exp"}, ledger: map[string]float64{"exp": used},
		lines: []budgetLine{{
			ID: "bl1", BudgetID: "b1", Name: "Rent", Amount: 1000,
			PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), PeriodEnd: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		}},
	}
	return &Service{deps: depstest.Complete(pluginkit.ServiceDeps{Outbox: outbox, Registry: registry}), store: store}, outbox, store
}

func expenseOf(amount float64) plugincaps.BudgetCheckRequest {
	return plugincaps.BudgetCheckRequest{
		TenantID: "t1", CompanyID: "c1", DocumentType: plugincaps.BudgetDocExpense, DocumentID: "e1",
		Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: amount,
	}
}

func namesTheBudgetRule(err error) bool {
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) {
		return false
	}
	details, _ := refusal.Details.(map[string]any)
	return details["rule"] == budgetingOveragePolicyLogicKey
}

// A rule that wants an approval holds a document back from everybody but the
// people who may approve budgets, whether it goes over the budget or not, and
// the company's reason reaches whoever is refused.
func TestCheckBudget_RuleThatWantsAnApproval(t *testing.T) {
	runner.Register(&companyBudgetRule{stubBudgetPolicyRunner{out: map[string]any{"action": "require_approval", "reason": "Ask Mona before the rent."}}})
	t.Cleanup(func() { runner.Register(nil) })
	for _, mode := range []string{"warn", "block"} {
		for name, tc := range map[string]struct {
			amount float64
			says   string
		}{
			"over":   {200, `Budget "Rent" (2026-01-01 to 2026-12-31): committed 900.00 + this document 200.00 = 1100.00 exceeds the budget of 1000.00 by 100.00 (Ask Mona before the rent)`},
			"within": {50, `Budget "Rent" (2026-01-01 to 2026-12-31): this document takes it to 950.00 of 1000.00 (95%) (Ask Mona before the rent)`},
		} {
			svc, outbox, _ := ruledBudgetService(t, mode, 900, false)
			_, err := svc.CheckBudget(context.Background(), expenseOf(tc.amount))
			if !apperr.IsBadRequest(err) || !strings.HasSuffix(err.Error(), ": "+tc.says+". Somebody who may approve budgets, such as a company administrator, has to do this") {
				t.Errorf("%s, %s: err = %v", mode, name, err)
			}
			if !namesTheBudgetRule(err) {
				t.Errorf("%s, %s: the refusal does not lead to the rule: %v", mode, name, err)
			}
			if len(outbox.events) != 0 {
				t.Errorf("%s, %s: a refused document raised %+v", mode, name, outbox.events)
			}

			waiting := expenseOf(tc.amount)
			waiting.MayWait = true
			res, err := svc.CheckBudget(context.Background(), waiting)
			if err != nil || !res.NeedsApproval || !reflect.DeepEqual(res.Warnings, []string{tc.says}) || len(outbox.events) != 0 {
				t.Errorf("%s, %s: a document that may wait: %+v, %v, events %+v", mode, name, res, err, outbox.events)
			}

			approved := expenseOf(tc.amount)
			approved.Approved = true
			res, err = svc.CheckBudget(context.Background(), approved)
			if err != nil || res.NeedsApproval || !reflect.DeepEqual(res.Warnings, []string{tc.says}) {
				t.Errorf("%s, %s: an approved document: %+v, %v", mode, name, res, err)
			}

			svc, outbox, _ = ruledBudgetService(t, mode, 900, true)
			res, err = svc.CheckBudget(context.Background(), expenseOf(tc.amount))
			if err != nil || res.NeedsApproval || !reflect.DeepEqual(res.Warnings, []string{tc.says}) {
				t.Errorf("%s, %s: somebody who approves budgets: %+v, %v", mode, name, res, err)
			}
			if name == "over" && len(outbox.events) != 1 {
				t.Errorf("%s: the overrun raised %+v", mode, outbox.events)
			}
		}
	}
}

// An administrator who sent a document has their say over its budget once the
// request is approved. One that waits, was sent back or withdrawn says nothing.
func TestCheckBudget_RequestThatIsNotApproved(t *testing.T) {
	runner.Register(&companyBudgetRule{stubBudgetPolicyRunner{out: map[string]any{"action": "require_approval"}}})
	t.Cleanup(func() { runner.Register(nil) })
	for _, status := range []string{"pending", "rejected", "cancelled"} {
		svc, _, _ := ruledBudgetService(t, "warn", 900, false)
		if _, err := svc.deps.CRUD.Create(context.Background(), "ApprovalWorkflow", map[string]any{
			"entity_type": "expense", "entity_id": "e1", "status": status, "created_by_id": "owner",
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CheckBudget(context.Background(), expenseOf(200)); !namesTheBudgetRule(err) {
			t.Errorf("%s: err = %v", status, err)
		}
	}
}

// A warning inside the budget is returned when a rule of the company's own
// gives it. The platform's example only raises its alert there.
func TestCheckBudget_WarningWithinTheBudget(t *testing.T) {
	runner.Register(&companyBudgetRule{stubBudgetPolicyRunner{out: map[string]any{"action": "warn", "reason": "nearly_spent"}}})
	t.Cleanup(func() { runner.Register(nil) })
	svc, _, _ := ruledBudgetService(t, "warn", 600, false)
	res, err := svc.CheckBudget(context.Background(), expenseOf(100))
	want := []string{`Budget "Rent" (2026-01-01 to 2026-12-31): this document takes it to 700.00 of 1000.00 (70%) (nearly spent)`}
	if err != nil || res.OverBudget || !reflect.DeepEqual(res.Warnings, want) {
		t.Errorf("the company's rule: %+v, %v", res, err)
	}

	runner.Register(&platformBudgetRule{out: map[string]any{"action": "warn", "warning_ratio": 0.8, "reason": "budget_warning"}})
	svc, outbox, store := ruledBudgetService(t, "warn", 750, false)
	res, err = svc.CheckBudget(context.Background(), expenseOf(100))
	if err != nil || len(res.Warnings) != 0 || len(outbox.events) != 1 || store.locked {
		t.Errorf("the platform's example: %+v, %v, events %+v, locked %v", res, err, outbox.events, store.locked)
	}
	res, err = svc.CheckBudget(context.Background(), expenseOf(300))
	if err != nil || len(res.Warnings) != 1 || strings.Contains(res.Warnings[0], "budget exceeded") {
		t.Errorf("the platform's example, over budget: %+v, %v", res, err)
	}
}

// A refusal by the company's rule carries its reason and leads to the rule,
// and an answer the module does not know leaves the company's setting in
// charge.
func TestCheckBudget_BlockAndNoAnswer(t *testing.T) {
	rule := &companyBudgetRule{stubBudgetPolicyRunner{out: map[string]any{"action": "block", "reason": "The rent budget is closed"}}}
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
	svc, _, store := ruledBudgetService(t, "warn", 900, true)
	_, err := svc.CheckBudget(context.Background(), expenseOf(200))
	if !apperr.IsBadRequest(err) || !strings.HasSuffix(err.Error(), "by 100.00 (The rent budget is closed)") || !namesTheBudgetRule(err) {
		t.Errorf("blocked: %v", err)
	}
	if !store.locked {
		t.Error("two documents checked at once under the company's rule do not take turns")
	}

	for _, answer := range []map[string]any{{}, {"action": "escalate"}} {
		rule.out = answer
		svc, _, _ = ruledBudgetService(t, "block", 900, true)
		if _, err := svc.CheckBudget(context.Background(), expenseOf(200)); !apperr.IsBadRequest(err) {
			t.Errorf("%v under a hard stop: %v", answer, err)
		}
		svc, _, _ = ruledBudgetService(t, "warn", 900, false)
		if res, err := svc.CheckBudget(context.Background(), expenseOf(200)); err != nil || len(res.Warnings) != 1 {
			t.Errorf("%v under a warning: %+v, %v", answer, res, err)
		}
	}
}
