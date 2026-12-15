package billing

import (
	"context"
	"testing"

	billingsvc "github.com/LinearBits/linear-erp/internal/modules/billing/service"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestPlanFunctionsAreOperatorOnly(t *testing.T) {
	reg := functions.NewRegistry()
	registerPlanFunctions(reg, billingsvc.NewService(&mockBillingRepository{}, nil))
	tenantAdmin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	for _, name := range []string{"platformListPlans", "platformSavePlan"} {
		if _, err := reg.Dispatch(tenantAdmin, name, []byte(`{}`)); !apperr.IsForbidden(err) {
			t.Fatalf("%s as a tenant admin: want forbidden, got %v", name, err)
		}
	}
	operator := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op", Role: "platform_admin"})
	if _, err := reg.Dispatch(operator, "platformListPlans", []byte(`{}`)); err != nil {
		t.Fatalf("operator list plans: %v", err)
	}
	for _, scope := range []tenant.Scope{
		{TenantID: "t1", UserID: "op", Role: "platform_admin"},
		{TenantID: "t1", UserID: "op", Role: "tenant_admin", ImpersonatorID: "op", ImpersonatorRole: "platform_admin"},
	} {
		ctx := tenant.WithScope(context.Background(), scope)
		for _, name := range []string{"platformListPlans", "platformSavePlan"} {
			if _, err := reg.Dispatch(ctx, name, []byte(`{}`)); !apperr.IsForbidden(err) {
				t.Fatalf("%s with tenant scope: want forbidden, got %v", name, err)
			}
		}
	}
}
