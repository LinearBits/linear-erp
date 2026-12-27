package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestValidateSaleAccountCredit_RejectsOverLimit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id":              "cust-1",
		"tenant_id":       "t1",
		"company_id":      "c1",
		"credit_limit":    5000.0,
		"account_balance": 2500.0,
		"allow_credit":    true,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))

	_, err := svc.(*DefaultService).validateSaleAccountCredit(ctx, saleParams{
		CustomerID:    "cust-1",
		PaymentMethod: "account_credit",
		Total:         decimal.NewFromInt(3000),
	})
	if err == nil {
		t.Fatal("expected credit validation error")
	}
}

func TestValidateSaleAccountCredit_AllowsWithinLimit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id":              "cust-1",
		"tenant_id":       "t1",
		"company_id":      "c1",
		"credit_limit":    5000.0,
		"account_balance": 500.0,
		"allow_credit":    true,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))

	_, err := svc.(*DefaultService).validateSaleAccountCredit(ctx, saleParams{
		CustomerID:    "cust-1",
		PaymentMethod: "account_credit",
		Total:         decimal.NewFromInt(1000),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateSalesCreditCheck_UsesLogicTable(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"approved":         false,
				"limit_remaining":  0.0,
				"rejection_reason": "High-risk customers require manager approval above 5000",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := evaluateSalesCreditCheck(ctx, "cust-1", 6000, 20000, 0, "high")
	if out.Approved {
		t.Fatal("expected logic table to reject high-risk order")
	}
}

// 16.26 + 0.01 is 16.270000000000003 in floating point: a charge that takes
// the balance exactly to the limit is within it.
func TestEvaluateSalesCreditCheck_AllowsReachingTheLimitExactly(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if out := evaluateSalesCreditCheck(ctx, "cust-1", 0.01, 16.27, 16.26, "medium"); !out.Approved {
		t.Fatalf("a charge reaching the limit exactly was declined: %+v", out)
	}
	if out := evaluateSalesCreditCheck(ctx, "cust-1", 0.02, 16.27, 16.26, "medium"); out.Approved {
		t.Fatal("a charge above the limit was approved")
	}
}

// A customer with credit on their account owes nothing: the rule is told 0, and
// has the credit in what is left.
func TestEvaluateSalesCreditCheck_NeverTellsADebtBelowZero(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	asked := publish(t, "platform", ruleTable{salesCreditCheckLogicKey: always(map[string]any{"approved": true})})
	if out := evaluateSalesCreditCheck(ctx, "cust-1", 120, 100, -50, "medium"); !out.Approved {
		t.Fatalf("a charge within the limit and the credit was declined: %+v", out)
	}
	if in := asked.last(t, salesCreditCheckLogicKey); in["open_balance"] != 0.0 || in["available_credit"] != 150.0 {
		t.Fatalf("the rule was told %v", in)
	}
}
