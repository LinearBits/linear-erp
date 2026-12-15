package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	types "github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSubmitExpenseForApproval_RejectsCrossTenantExpense(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "employee", UserID: "emp-user"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{Output: map[string]any{"auto_approve": true}},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user",
		"id":            "exp-other",
		"tenant_id":     "t2",
		"company_id":    "c2",
		"amount":        50.0,
		"status":        "Draft",
	})

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}()}), repomock.NoOp{})
	_, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{
		ExpenseID: "exp-other",
	})
	if err == nil {
		t.Fatal("expected cross-tenant expense to be rejected")
	}
}

func TestSubmitExpenseForApproval_IgnoresSpoofedRequesterRole(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "employee", UserID: "emp-user"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":            false,
				"primary_approver_role":   "manager",
				"secondary_approver_role": "",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user",
		"id":            "exp-spoof",
		"tenant_id":     "t1",
		"company_id":    "c1",
		"amount":        500.0,
		"status":        "Draft",
	})

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}()}), repomock.NoOp{})
	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{
		ExpenseID: "exp-spoof",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "pending" {
		t.Fatalf("expected pending when requester role is derived from context, got %v", out["status"])
	}
}

// Ensure route key constant is referenced so refactors don't silently break approval wiring.
var _ = route.ApprovalRouteLogicKey

// Claims are self-service: another staff user cannot submit someone's claim.
func TestSubmitExpenseForApproval_OnlyTheClaimant(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier", UserID: "someone-else"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"id": "exp-other", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "draft", "created_by_id": "emp-user",
	})
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}()}), repomock.NoOp{})
	if _, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp-other"}); err == nil || !apperr.IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}
