package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Sign-in security binds the whole workspace: the admin of one company holds
// settings:configure but cannot change it.
func TestWorkspaceSignInSecurityNeedsAWorkspaceOwner(t *testing.T) {
	svc := &DefaultService{}
	for _, role := range []string{"company_admin", "manager", ""} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "c1", UserID: "u1", Role: role})
		if _, err := svc.UpdateTenantSsoConfig(ctx, types.UpdateTenantSsoConfigRequest{}); apperr.HTTPStatus(err) != 403 {
			t.Errorf("%q changed single sign-on: err=%v", role, err)
		}
		if _, err := svc.DeleteTenantSsoConfig(ctx, struct{}{}); apperr.HTTPStatus(err) != 403 {
			t.Errorf("%q removed single sign-on: err=%v", role, err)
		}
		if _, err := svc.UpdateTenantWorkspacePolicies(ctx, types.UpdateWorkspacePoliciesRequest{}); apperr.HTTPStatus(err) != 403 {
			t.Errorf("%q changed the MFA policy: err=%v", role, err)
		}
	}
	if _, err := requireWorkspaceAdmin(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", Role: "tenant_admin"})); err != nil {
		t.Errorf("a workspace owner was refused: %v", err)
	}
}
