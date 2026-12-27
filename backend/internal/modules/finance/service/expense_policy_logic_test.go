package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubExpensePolicyRunner struct{ out map[string]any }

func (s *stubExpensePolicyRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != financeExpensePolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 2}}, nil
}
func (*stubExpensePolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubExpensePolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateExpensePolicy(t *testing.T) {
	exec := &stubExpensePolicyRunner{out: map[string]any{"allowed": false, "reason": "missing_receipt"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluateExpensePolicy(context.Background(), "USD", false, 500, "travel", "employee"); err == nil || !strings.Contains(err.Error(), "missing receipt") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "auto_approve": true, "requires_receipt": false}
	res, err := evaluateExpensePolicy(context.Background(), "USD", true, 25, "meals", "employee")
	if err != nil || !res.usedLogic || !res.autoApprove {
		t.Fatalf("got res=%+v err=%v", res, err)
	}
}

// An expense that the company's rule on expenses approves at once names that
// rule as its approver, and not the approval policy, which was never asked.
func TestSubmitExpense_NamesTheRuleThatApprovedIt(t *testing.T) {
	runner.Register(&stubExpensePolicyRunner{out: map[string]any{"allowed": true, "auto_approve": true}})
	t.Cleanup(func() { runner.Register(nil) })
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp", "tenant_id": "t1", "company_id": "c1", "amount": 12.0, "status": "draft", "created_by_id": "u1"})
	svc, ctx := newHookTestService(t, mock, accrualFinance())
	if _, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp"}); err != nil {
		t.Fatal(err)
	}
	if row := expenseStatus(t, ctx, mock, "exp"); row["status"] != "approved" || row["approved_by"] != "policy:finance.expense_policy" {
		t.Fatalf("expense = %v", row)
	}
}

type receiptRuleRunner struct{ sawReceipt []any }

func (r *receiptRuleRunner) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != financeExpensePolicyLogicKey {
		return &runner.Result{Output: map[string]any{"auto_approve": false, "primary_approver_role": "manager"}}, nil
	}
	r.sawReceipt = append(r.sawReceipt, in["has_receipt"])
	return &runner.Result{Output: map[string]any{"allowed": in["has_receipt"], "reason": "missing_receipt"}, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*receiptRuleRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*receiptRuleRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

type countedFiles struct {
	plugincaps.AttachmentsPort
	counts map[string]int
}

func (f countedFiles) CountRecordFiles(_ context.Context, tenantID, companyID, entity string, ids []string) (map[string]int, error) {
	if tenantID != "t1" || companyID != "c1" || entity != "Expense" || len(ids) != 1 {
		return nil, nil
	}
	return map[string]int{ids[0]: f.counts[ids[0]]}, nil
}

// A company that asks for a receipt gets the claim once a file is kept with
// it; a receipt sent as a link still counts, and an empty claim is refused.
func TestSubmitExpense_AFileKeptWithItIsItsReceipt(t *testing.T) {
	rule := &receiptRuleRunner{}
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
	repo := testutil.NewMockEntityRepository()
	for id, raw := range map[string]map[string]any{
		"with-file": nil, "with-link": {"receipt_urls": []any{"https://files.example/r.pdf"}}, "with-nothing": {"receipt_urls": []any{}},
	} {
		repo.Seed("Expense", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "draft", "created_by_id": "emp-user", "raw_payload": raw,
		})
	}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAttachments, countedFiles{counts: map[string]int{"with-file": 1}})
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}), repomock.NoOp{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "employee", UserID: "emp-user"})
	for id, accepted := range map[string]bool{"with-file": true, "with-link": true, "with-nothing": false} {
		_, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: id})
		if accepted != (err == nil) {
			t.Errorf("%s: err = %v", id, err)
		}
		if err != nil && !strings.Contains(err.Error(), "missing receipt") {
			t.Errorf("%s: refused for another reason: %v", id, err)
		}
	}
	if len(rule.sawReceipt) != 3 {
		t.Errorf("the rule was asked %d times", len(rule.sawReceipt))
	}
}
