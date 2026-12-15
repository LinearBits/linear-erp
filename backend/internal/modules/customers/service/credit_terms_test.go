package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A role that may not approve orders asks for credit terms instead of
// granting them: the save keeps none and records the limit asked for.
func TestGuardCreditTerms_EmptyRoleStillNeedsManager(t *testing.T) {
	svc := NewService(customersPushDeps(testutil.NewMockEntityRepository())).(*DefaultService)
	svc.authz = goodwillAuthz{manager: false}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "")
	data := map[string]any{"credit_limit": 500.0, "allow_credit": true, "requested_credit_limit": 9e9}
	if err := svc.guardCreditTerms(ctx, "", data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["credit_limit"]; ok || data["allow_credit"] != nil || data["requested_credit_limit"] != 500.0 {
		t.Fatalf("non-manager save = %v, want the limit asked for only", data)
	}
	svc.authz = goodwillAuthz{manager: true}
	data = map[string]any{"credit_limit": 500.0, "requested_credit_limit": 1.0}
	if err := svc.guardCreditTerms(ctx, "", data); err != nil {
		t.Fatalf("manager refused: %v", err)
	}
	if data["credit_limit"] != 500.0 || data["allow_credit"] != true || data["requested_credit_limit"] != nil {
		t.Fatalf("manager save = %v, want the limit applied and credit on", data)
	}
	// Credit explicitly off keeps it off, whatever the limit.
	data = map[string]any{"credit_limit": 500.0, "allow_credit": false}
	if err := svc.guardCreditTerms(ctx, "", data); err != nil {
		t.Fatal(err)
	}
	if data["credit_limit"] != 500.0 || data["allow_credit"] != nil {
		t.Fatalf("credit off save = %v, want the limit only", data)
	}
}

func TestCustomerUpdateChecksCreditTermsAgainstLockedRow(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "customer-1", "tenant_id": "t1", "company_id": "c1",
		"full_name": "Alice", "status": "active", "credit_limit": 500.0, "allow_credit": true,
	})
	svc := NewService(customersPushDeps(repo)).(*DefaultService)
	svc.authz = goodwillAuthz{manager: false}
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier", "")
	if _, err := svc.Update(ctx, "customer-1", map[string]any{"full_name": "Alice Smith"}); err != nil {
		t.Fatalf("unrelated customer update: %v", err)
	}
	if _, err := svc.Update(ctx, "customer-1", map[string]any{"credit_limit": 500.0}); err != nil {
		t.Fatalf("unchanged credit limit: %v", err)
	}
	svc.authz = goodwillAuthz{manager: true}
	if _, err := svc.Update(ctx, "customer-1", map[string]any{"credit_limit": 750.0}); err != nil {
		t.Fatalf("manager credit limit update: %v", err)
	}
	svc.authz = goodwillAuthz{manager: false}
	staleTypedRead := newStubCustomerRepo()
	staleTypedRead.custRepo.stubCustomer = &types.Customer{CreditLimit: 500}
	svc.custRepo = staleTypedRead.custRepo
	if _, err := svc.Update(ctx, "customer-1", map[string]any{"credit_limit": 500.0}); err != nil {
		t.Fatalf("stale credit limit echo: %v", err)
	}
	row, err := repo.Get(ctx, "Customer", "customer-1")
	if err != nil || row["credit_limit"] != 750.0 || conv.ToFloat64(row["requested_credit_limit"]) != 500 {
		t.Fatalf("after a stale echo: limit %v, asked %v, err=%v; want 750 kept and 500 asked for", row["credit_limit"], row["requested_credit_limit"], err)
	}
	requests, _, _ := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_type": "customer_credit_limit", "entity_id": "customer-1"}, 5, 0)
	if len(requests) != 1 || requests[0]["status"] != "pending" {
		t.Fatalf("approval requests = %v, want one pending", requests)
	}

	// Approved, the limit applies and credit is on; the request is cleared.
	if err := svc.applyCreditLimitOutcome(ctx, "customer-1", "approved", ""); err != nil {
		t.Fatal(err)
	}
	row, _ = repo.Get(ctx, "Customer", "customer-1")
	if conv.ToFloat64(row["credit_limit"]) != 500 || row["allow_credit"] != true || row["requested_credit_limit"] != nil {
		t.Fatalf("after approval = %v", row)
	}
	if err := svc.applyCreditLimitOutcome(ctx, "customer-1", "approved", ""); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("a second outcome returned %v, want conflict", err)
	}
}

func TestCreditLimitRequestRejected(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "customer-1", "tenant_id": "t1", "company_id": "c1",
		"full_name": "Alice", "status": "active", "credit_limit": 100.0, "allow_credit": false,
	})
	svc := NewService(customersPushDeps(repo)).(*DefaultService)
	svc.authz = goodwillAuthz{manager: false}
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier", "")
	if _, err := svc.Update(ctx, "customer-1", map[string]any{"allow_credit": true}); err != nil {
		t.Fatal(err)
	}
	row, _ := repo.Get(ctx, "Customer", "customer-1")
	if row["allow_credit"] != false || conv.ToFloat64(row["requested_credit_limit"]) != 100 {
		t.Fatalf("turning credit on asked = %v", row)
	}
	if err := svc.applyCreditLimitOutcome(ctx, "customer-1", "rejected", "no"); err != nil {
		t.Fatal(err)
	}
	row, _ = repo.Get(ctx, "Customer", "customer-1")
	if row["allow_credit"] != false || conv.ToFloat64(row["credit_limit"]) != 100 || row["requested_credit_limit"] != nil {
		t.Fatalf("after rejection = %v", row)
	}
}

func TestGuardCreditTerms_RefusesNegativeLimit(t *testing.T) {
	svc := NewService(customersPushDeps(testutil.NewMockEntityRepository())).(*DefaultService)
	svc.authz = goodwillAuthz{manager: true}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "")
	for _, data := range []map[string]any{
		{"credit_limit": -50.0},
		{"credit_limit": "unknown"},
		{"credit_limit": 123.12345},
		{"allow_credit": "perhaps"},
	} {
		if err := svc.guardCreditTerms(ctx, "", data); apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("credit terms %v returned %v, want validation", data, err)
		}
	}
}

func TestCommittedCreditTermsCancelOlderApprovals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		manager bool
		patch   map[string]any
		allow   bool
		limit   float64
	}{
		{"disabling credit", false, map[string]any{"allow_credit": false}, false, 500},
		{"applying a new limit", true, map[string]any{"credit_limit": 900.0}, true, 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Customer", map[string]any{
				"id": "customer-1", "tenant_id": "t1", "company_id": "c1",
				"full_name": "Alice", "status": "active", "credit_limit": 500.0, "allow_credit": true,
			})
			svc := NewService(customersPushDeps(repo)).(*DefaultService)
			ctx := testutil.ScopedContext(t, "t1", "c1", "cashier", "")
			svc.authz = goodwillAuthz{manager: false}
			if _, err := svc.Update(ctx, "customer-1", map[string]any{"credit_limit": 750.0}); err != nil {
				t.Fatal(err)
			}
			svc.authz = goodwillAuthz{manager: tc.manager}
			if _, err := svc.Update(ctx, "customer-1", tc.patch); err != nil {
				t.Fatal(err)
			}
			customer, _ := repo.Get(ctx, "Customer", "customer-1")
			if customer["allow_credit"] != tc.allow || conv.ToFloat64(customer["credit_limit"]) != tc.limit ||
				customer["requested_credit_limit"] != nil {
				t.Fatalf("current terms = %v", customer)
			}
			requests, _, _ := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_type": "customer_credit_limit", "entity_id": "customer-1"}, 5, 0)
			if len(requests) != 1 || requests[0]["status"] != "cancelled" {
				t.Fatalf("superseded approval requests = %v", requests)
			}
		})
	}
}
