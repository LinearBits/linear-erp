package rbac

import (
	"context"
	"slices"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestListBuiltInRolesSaysWhatTheServerEnforces(t *testing.T) {
	svc, _ := rbacSvcWithRepo(t)
	scoped := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: role})
	}
	roles, err := svc.ListBuiltInRoles(scoped("company_admin"))
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]authtypes.BuiltInRole{}
	for _, role := range roles {
		byType[role.RoleType] = role
		for resource, actions := range role.Permissions {
			for _, action := range actions {
				if resource != "*" && action != "*" && !platformauth.HasPermission(role.RoleType, resource, platformauth.Action(action)) {
					t.Errorf("%s: %s %s is listed but refused", role.RoleType, action, resource)
				}
			}
		}
	}
	if len(roles) != 10 || len(byType) != 10 {
		t.Fatalf("roles = %d, want the 10 a company gives", len(roles))
	}
	if !slices.Contains(byType["cashier"].Permissions["sale"], "create") {
		t.Errorf("cashier sale = %v, want create", byType["cashier"].Permissions["sale"])
	}
	if got := byType["employee"].Permissions["journal"]; len(got) != 0 {
		t.Errorf("employee journal = %v, want nothing", got)
	}
	if _, err := svc.ListBuiltInRoles(scoped("cashier")); err == nil {
		t.Error("a cashier read the roles")
	}
}
