package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestPlatformTemplateWritesNeedPlatformGrant(t *testing.T) {
	scope := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "11111111-1111-4111-8111-111111111111", CompanyID: "c1", UserID: "u1", Role: role,
		})
	}
	// Tenant and company admins hold workflowlogic/workflowtemplates edit in
	// their own tenant; platform templates are shared by every tenant.
	for _, role := range []string{"tenant_admin", "company_admin", "owner", "manager"} {
		ctx := scope(role)
		if err := checkPlatformLogicWrite(ctx); err == nil {
			t.Errorf("%s must not write platform logic templates", role)
		}
		if err := checkPlatformWorkflowWrite(ctx); err == nil {
			t.Errorf("%s must not write platform workflow templates", role)
		}
	}
	ctx := scope("platform_admin")
	if err := checkPlatformLogicWrite(ctx); err != nil {
		t.Errorf("platform_admin must write platform logic templates: %v", err)
	}
	if err := checkPlatformWorkflowWrite(ctx); err != nil {
		t.Errorf("platform_admin must write platform workflow templates: %v", err)
	}
}
