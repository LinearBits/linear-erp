package credentials

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// posEditAuthz grants pos:edit to the listed users only.
type posEditAuthz struct {
	authztest.DenyAll
	allowed map[string]bool
}

func (a posEditAuthz) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: a.allowed[req.UserID] && req.Resource == "pos" && req.Action == plugincaps.ActionEdit}
}

func TestCheckPOSRoleAccess_CustomRolesFollowPOSEditPermission(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, posEditAuthz{allowed: map[string]bool{"operator-1": true}})
	svc := newTestService(t, Deps{
		Registry: reg,
		Users: &fakeUsers{rolesByUserID: map[string]string{
			"cashier-1":  "cashier",
			"operator-1": "store_operator",
			"analyst-1":  "store_analyst",
			"none-1":     "",
		}},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"})

	for user, want := range map[string]bool{
		"cashier-1":  true,  // built-in POS role
		"operator-1": true,  // custom role granted pos:edit
		"analyst-1":  false, // custom role without pos:edit
		"none-1":     false, // no role at all
	} {
		if got := svc.checkPOSRoleAccess(ctx, user, "") == nil; got != want {
			t.Errorf("checkPOSRoleAccess(%s) allowed=%v, want %v", user, got, want)
		}
	}
}
