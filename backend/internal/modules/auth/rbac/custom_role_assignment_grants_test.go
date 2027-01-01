package rbac

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type delegatedAccessControlDB struct {
	roleID string
}

type singleGrantRows struct {
	done bool
}

func (r *singleGrantRows) Next() bool {
	if r.done {
		return false
	}
	r.done = true
	return true
}
func (r *singleGrantRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = "accesscontrol"
	*(dest[1].(*string)) = "manage"
	*(dest[2].(*bool)) = true
	return nil
}
func (r *singleGrantRows) Close() error { return nil }
func (r *singleGrantRows) Err() error   { return nil }

func (d delegatedAccessControlDB) QueryContext(_ context.Context, _ string, args ...any) (platformauth.Rows, error) {
	if len(args) > 0 && args[0] == d.roleID {
		return &singleGrantRows{}, nil
	}
	return &singleGrantRows{done: true}, nil
}

func managerWithAccessControl(t *testing.T, userID string) context.Context {
	t.Helper()
	const customID = "mgr-accesscontrol-custom"
	platformauth.SetCustomRoleLoader(platformauth.NewCustomRoleLoader(delegatedAccessControlDB{roleID: customID}))
	t.Cleanup(func() { platformauth.SetCustomRoleLoader(nil) })
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: userID,
		Role: customID, RoleID: customID, BaseRoleType: "manager",
	})
}

// A custom role built on cashier may grant more than a cashier has. A manager
// delegated accesscontrol:manage can assign cashier, but must not hand out a
// grant they do not hold themselves by assigning such a role; an administrator
// who holds it can.
func TestAssignUserRole_CustomRoleGrantsMustBeHeldByTheCaller(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("Role", map[string]any{
		"id": "custom-cashier", "tenant_id": "t1", "company_id": "c1",
		"base_role_type": "cashier", "is_active": true, "is_system_role": false,
	})
	repo.Seed("RolePermission", map[string]any{
		"id": "grant-1", "role_id": "custom-cashier", "resource": "systemsetting", "action": "configure", "granted": true,
	})
	req := authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "cashier", RoleID: "custom-cashier", TenantID: "t1", CompanyID: "c1",
	}

	manager := managerWithAccessControl(t, "mgr")
	_, err := svc.AssignUserRole(manager, req)
	if apperr.HTTPStatus(err) != http.StatusForbidden || !strings.Contains(err.Error(), "grants a permission") {
		t.Fatalf("manager assigning a role with an unheld grant: err = %v, want 403", err)
	}
	rows, _, _ := repo.List(manager, "UserRole", map[string]any{"member_id": "target"}, 10, 0)
	if len(rows) != 0 {
		t.Fatalf("refused assignment left rows: %v", rows)
	}

	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})
	if _, err := svc.AssignUserRole(admin, req); err != nil {
		t.Fatalf("administrator assigning the role: %v", err)
	}
}

// A failed row of a bulk role update tells the caller why it was refused, but
// never carries a database error's text.
func TestBulkRoleFailureMessage_HidesInternalErrors(t *testing.T) {
	ctx := context.Background()
	internal := apperr.Internal("create user role", errors.New(`pq: duplicate key value violates "user_roles_pkey" (secret detail)`))
	if got := bulkRoleFailureMessage(ctx, "u1", internal); strings.Contains(got, "secret detail") || strings.Contains(got, "pq:") {
		t.Fatalf("internal error leaked: %q", got)
	}
	if got := bulkRoleFailureMessage(ctx, "u1", apperr.Forbidden("cannot assign a role outside the caller's company")); got != "cannot assign a role outside the caller's company" {
		t.Fatalf("refusal message = %q", got)
	}
}
