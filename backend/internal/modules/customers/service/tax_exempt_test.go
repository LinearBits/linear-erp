package service

import (
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Only a manager makes a customer tax exempt (or ends it); a save that
// repeats the stored value passes for anyone, and a non-boolean is refused.
func TestGuardTaxExempt(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "A", "tax_exempt": true})
	svc := NewService(customersPushDeps(repo)).(*DefaultService)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "")

	svc.authz = goodwillAuthz{manager: false}
	if err := svc.guardTaxExempt(ctx, "", map[string]any{"tax_exempt": true}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier making a customer exempt: err %v, want forbidden", err)
	}
	if err := svc.guardTaxExempt(ctx, "cust-1", map[string]any{"tax_exempt": false}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier ending an exemption: err %v, want forbidden", err)
	}
	same := map[string]any{"tax_exempt": true, "full_name": "B"}
	if err := svc.guardTaxExempt(ctx, "cust-1", same); err != nil {
		t.Fatalf("unchanged value refused: %v", err)
	}
	if _, kept := same["tax_exempt"]; kept {
		t.Fatal("an unchanged tax_exempt should be dropped from the save")
	}
	if err := svc.guardTaxExempt(ctx, "", map[string]any{"tax_exempt": false}); err != nil {
		t.Fatalf("a new non-exempt customer refused: %v", err)
	}
	if err := svc.guardTaxExempt(ctx, "", map[string]any{"tax_exempt": "yes"}); err == nil {
		t.Fatal("a non-boolean tax_exempt was accepted")
	}

	svc.authz = goodwillAuthz{manager: true}
	if err := svc.guardTaxExempt(ctx, "cust-1", map[string]any{"tax_exempt": false}); err != nil {
		t.Fatalf("manager refused: %v", err)
	}
}
