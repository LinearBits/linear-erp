package capabilities

import (
	"context"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type tillsByBranch map[string]string

func (t tillsByBranch) RegisterWarehouse(_ context.Context, _, _, registerID string) (string, bool, error) {
	warehouse, ok := t[registerID]
	return warehouse, ok, nil
}

func (t tillsByBranch) RegistersIn(context.Context, string, string, []string) ([]string, error) {
	return nil, nil
}

type neverAllows struct{ roleID, resource, action string }

func (n neverAllows) EvaluateRestrictions(_ context.Context, roleID, _, resource string, action platformauth.Action) bool {
	return roleID != n.roleID || resource != n.resource || string(action) != n.action
}

// A role for another branch gives nothing at a till, but what it never allows
// is refused there as everywhere else.
func TestAuthorize_AtATillKeepsWhatAnotherBranchsRoleNeverAllows(t *testing.T) {
	platformauth.SetBranchRegisters(func(context.Context) (plugincaps.POSRegistersPort, error) {
		return tillsByBranch{"till-north": "north", "till-south": "south"}, nil
	})
	t.Cleanup(func() { platformauth.SetBranchRegisters(nil) })
	platformauth.SetABACEvaluator(neverAllows{roleID: "no-voids", resource: "sale", action: "void"})
	t.Cleanup(func() { platformauth.SetABACEvaluator(platformauth.NewRolePolicyABACEvaluator()) })

	role := func(user, id, kind string, more map[string]any) map[string]any {
		row := map[string]any{"id": user + id, "auth_user_id": user, "tenant_id": "t1", "company_id": "c1", "role_type": kind, "status": "active", "is_active": true}
		for k, v := range more {
			row[k] = v
		}
		return row
	}
	south := map[string]any{"role_id": "no-voids", "warehouse_ids": []string{"south"}}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		role("free", "1", "manager", nil),
		role("one", "1", "manager", nil), role("one", "2", "supervisor", south),
		role("two", "1", "manager", nil), role("two", "2", "accountant", nil), role("two", "3", "supervisor", south),
		role("owner", "1", "tenant_admin", nil), role("owner", "2", "supervisor", south),
		role("southern", "1", "supervisor", map[string]any{"warehouse_ids": []string{"south"}}),
	)
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	cashier := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier", TillRegisterID: "till-north",
	})
	for _, tc := range []struct {
		user, action string
		want         bool
	}{
		{"free", "void", true},
		{"one", "void", false},
		{"one", "view", true},
		{"two", "void", false},
		{"two", "view", true},
		{"owner", "void", true},
		{"southern", "view", false},
	} {
		res := port.Authorize(cashier, plugincaps.AuthorizeRequest{UserID: tc.user, TenantID: "t1", CompanyID: "c1", Resource: "sale", Action: tc.action})
		if res.Allowed != tc.want {
			t.Errorf("%s, sale:%s at the north till: allowed %v, want %v (%s)", tc.user, tc.action, res.Allowed, tc.want, res.Reason)
		}
	}
}
