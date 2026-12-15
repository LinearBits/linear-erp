package authcore

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCustomerScopeFiltersAndRecords(t *testing.T) {
	for _, role := range []tenant.Scope{
		{Role: "customer", CustomerID: "customer-1"},
		{Role: "custom-portal", BaseRoleType: "customer", RoleID: "role-1", CustomerID: "customer-1"},
	} {
		ctx := tenant.WithScope(t.Context(), role)
		if got := ResolveDataScopeTypeForBootstrap(ctx, role); got != "customer" {
			t.Fatalf("customer bootstrap scope = %q", got)
		}
		for _, entity := range []string{"Sale", "Invoice", "LoyaltyAccount", "LoyaltyLedger"} {
			input := map[string]any{"customer_id": "other", "status": "completed"}
			out := ApplyDataScopeToFilters(ctx, entity, input)
			if out["customer_id"] != "customer-1" || input["customer_id"] != "other" || out["status"] != "completed" {
				t.Fatalf("%s customer filter not enforced without mutation: %v / %v", entity, out, input)
			}
			for _, id := range []string{"customer-1", "other", ""} {
				if got := PassesDataScope(ctx, entity, map[string]any{"customer_id": id}); got != (id == "customer-1") {
					t.Fatalf("%s customer %q allowed=%v", entity, id, got)
				}
			}
		}
		if PassesDataScope(ctx, "Product", map[string]any{"customer_id": "customer-1"}) {
			t.Fatal("unsupported entity must fail closed")
		}
	}
}

func TestUnlinkedCustomerScopeFailsClosed(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{Role: "customer"})
	if PassesDataScope(ctx, "Sale", map[string]any{"customer_id": ""}) {
		t.Fatal("unlinked customer must not see anonymous sales")
	}
	if got := ApplyDataScopeToFilters(ctx, "Sale", nil)["id"]; got != "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("expected empty result predicate, got %v", got)
	}
}

func TestCustomerProgramsAreCompanyScoped(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{Role: "customer", CustomerID: "customer-1", CompanyID: "company-1"})
	if got := ApplyDataScopeToFilters(ctx, "LoyaltyProgram", map[string]any{"company_id": "other"})["company_id"]; got != "company-1" {
		t.Fatalf("program scope = %v", got)
	}
	if !PassesDataScope(ctx, "LoyaltyProgram", map[string]any{"company_id": "company-1"}) || PassesDataScope(ctx, "LoyaltyProgram", map[string]any{"company_id": "other"}) {
		t.Fatal("program company boundary failed")
	}
}
