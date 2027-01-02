package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGuardCreditTermsAllowsZeroLimitWhenCreditDisabled(t *testing.T) {
	t.Run("zeroing limit with allow_credit=false succeeds without approval", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Customer", map[string]any{
			"id": "cust-1", "tenant_id": "t1", "company_id": "c1",
			"full_name": "Alice", "status": "active", "credit_limit": 500.0, "allow_credit": true,
		})
		svc := NewService(customersPushDeps(repo)).(*DefaultService)
		svc.authz = goodwillAuthz{manager: false}
		ctx := testutil.ScopedContext(t, "t1", "c1", "cashier", "")
		if _, err := svc.Update(ctx, "cust-1", map[string]any{"credit_limit": 0.0, "allow_credit": false}); err != nil {
			t.Fatalf("unexpected error zeroing credit limit with allow_credit=false: %v", err)
		}
		customer, _ := repo.Get(ctx, "Customer", "cust-1")
		if conv.ToFloat64(customer["credit_limit"]) != 0 || customer["allow_credit"] != false {
			t.Fatalf("unexpected customer terms: %+v", customer)
		}
	})

	t.Run("zeroing limit when allow_credit is already false succeeds and does not stage approval", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Customer", map[string]any{
			"id": "cust-2", "tenant_id": "t1", "company_id": "c1",
			"full_name": "Bob", "status": "active", "credit_limit": 500.0, "allow_credit": false,
			"requested_credit_limit": 900.0,
		})
		svc := NewService(customersPushDeps(repo)).(*DefaultService)
		svc.authz = goodwillAuthz{manager: false}
		ctx := testutil.ScopedContext(t, "t1", "c1", "cashier", "")
		if _, err := svc.Update(ctx, "cust-2", map[string]any{"credit_limit": 0.0}); err != nil {
			t.Fatalf("unexpected error zeroing limit with credit already off: %v", err)
		}
		customer, _ := repo.Get(ctx, "Customer", "cust-2")
		if conv.ToFloat64(customer["credit_limit"]) != 0 || customer["allow_credit"] != false || customer["requested_credit_limit"] != nil {
			t.Fatalf("unexpected customer terms: %+v", customer)
		}
	})
}

func TestApplyCreditLimitOutcomeZeroLimitDoesNotEnableCredit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "cust-z", "tenant_id": "t1", "company_id": "c1",
		"full_name": "Zero", "status": "active", "credit_limit": 200.0, "allow_credit": false,
		"requested_credit_limit": 0.0,
	})
	svc := NewService(customersPushDeps(repo)).(*DefaultService)
	ctx := testutil.ScopedContext(t, "t1", "c1", "manager", "manager")
	if err := svc.applyCreditLimitOutcome(ctx, "cust-z", approvalchain.StatusApproved, ""); err != nil {
		t.Fatalf("applyCreditLimitOutcome: %v", err)
	}
	updated, err := repo.Get(ctx, "Customer", "cust-z")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if conv.ToFloat64(updated["credit_limit"]) != 0 || updated["allow_credit"] != false {
		t.Fatalf("expected allow_credit=false for zero approved limit, got %+v", updated)
	}
}
