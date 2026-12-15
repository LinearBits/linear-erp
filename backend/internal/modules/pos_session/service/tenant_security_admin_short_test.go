package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// One company's admin and a pos_admin PIN session both hold pos manage, and
// either could change the pairing, network and fingerprint policy of every
// company's tills.
func TestUpdateTenantSecurity_OnlyWorkspaceOwnerWrites(t *testing.T) {
	scoped := func(role, companyID string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: testTenantID, CompanyID: companyID, UserID: "caller", Role: role,
		})
	}
	req := types.TenantSecurityRequest{PairingMode: "any", AllowedCIDRs: []string{"0.0.0.0/0"}}
	for name, ctx := range map[string]context.Context{
		"company admin":         scoped("company_admin", testCompanyID),
		"pos_admin PIN session": scoped(types.RolePosAdmin, testCompanyID),
		"supervisor session":    scoped(types.RoleSupervisor, testCompanyID),
		"manager":               scoped("manager", ""),
		"no scope":              context.Background(),
	} {
		t.Run(name, func(t *testing.T) {
			pool := &scopeCapturingPOSPool{}
			svc, _ := newServiceOnPool(t, pool, nil)
			_, err := svc.UpdateTenantSecurity(ctx, testTenantID, "caller", req)
			if apperr.HTTPStatus(err) != http.StatusForbidden {
				t.Fatalf("tenant security write: %v, want 403", err)
			}
			if len(pool.execScopes) != 0 {
				t.Fatal("refused write reached persistence")
			}
		})
	}
	for name, ctx := range map[string]context.Context{
		"tenant admin":                     adminCtx(),
		"tenant admin in a company":        scoped("tenant_admin", testCompanyID),
		"owner":                            scoped("owner", testCompanyID),
		"platform admin acting for tenant": scoped("platform_admin", ""),
	} {
		t.Run(name, func(t *testing.T) {
			pool := &scopeCapturingPOSPool{}
			svc, _ := newServiceOnPool(t, pool, nil)
			if _, err := svc.UpdateTenantSecurity(ctx, testTenantID, "caller", req); err != nil {
				t.Fatalf("workspace owner was refused: %v", err)
			}
			if len(pool.execScopes) == 0 {
				t.Fatal("owner's write was not saved")
			}
		})
	}
}
