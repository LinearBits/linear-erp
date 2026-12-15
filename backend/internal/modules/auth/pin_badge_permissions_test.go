package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func mustPINHash(t *testing.T, pin string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	return string(h)
}

func effectivePerms(t *testing.T, res types.AuthActionResponse) map[string]map[string]bool {
	t.Helper()
	perms, ok := res.Data["effective_permissions"].(map[string]map[string]bool)
	if !ok {
		t.Fatalf("expected effective_permissions map[string]map[string]bool, got %T", res.Data["effective_permissions"])
	}
	return perms
}

// Standalone (pos_role-only) cashier: permissions come from the static role
// registry for their pos_role, and reflect the cashier's own grants.
func TestVerifyEmployeePIN_StandaloneReturnsOwnPermissions(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-stand": {"id": "e-stand", "tenant_id": "t1", "company_id": "c1", "user_id": "", "pos_pin_hash": mustPINHash(t, "4242"), "pos_role": "cashier"},
	}
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-stand"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	perms := effectivePerms(t, res)
	if !perms["pos"]["access"] {
		t.Errorf("cashier should have pos:access, got %+v", perms["pos"])
	}
	// Cashier must NOT hold manager/admin-only pos grants.
	if perms["pos"]["admin"] {
		t.Errorf("cashier must not have pos:admin, got %+v", perms["pos"])
	}
}

// Linked cashier: permissions come from the cashier's OWN active UserRole
// (here manager), which grants pos:admin — proving the linked path uses the
// employee's real role, not their pos_role fallback (cashier lacks pos:admin).
func TestVerifyEmployeePIN_LinkedUsesOwnUserRole(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-mgr": {"id": "e-mgr", "tenant_id": "t1", "company_id": "c1", "user_id": "u-mgr", "pos_pin_hash": mustPINHash(t, "4242"), "pos_role": "cashier"},
	}
	repo.data["UserRole"] = map[string]map[string]any{
		"ur-mgr": {"id": "ur-mgr", "auth_user_id": "u-mgr", "tenant_id": "t1", "role_type": "manager", "is_active": true},
	}
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u-mgr": {ID: "u-mgr", Status: "active"}}}
	deps := withAuthorization(testDeps(repo, userRepo, nil), capabilities.NewAuthorizationPort(repo, capabilities.NewAuthcorePermissionEngine()))
	svc := NewServices(deps, userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-mgr"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	perms := effectivePerms(t, res)
	if !perms["pos"]["admin"] {
		t.Errorf("linked manager cashier should have pos:admin from their UserRole, got %+v", perms["pos"])
	}
}

// companyScopedUserRoles lists UserRole rows the way the entity repository does
// for a scope that is not tenant-wide: the scope's company and tenant-wide
// assignments only.
type companyScopedUserRoles struct{ *stubEntityRepo }

func (r companyScopedUserRoles) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := r.stubEntityRepo.List(ctx, entity, filters, limit, offset)
	scope := tenant.FromContext(ctx)
	if err != nil || entity != "UserRole" || tenant.IsTenantAdminRole(scope.Role) {
		return rows, total, err
	}
	visible := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if company, _ := row["company_id"].(string); company == "" || company == scope.CompanyID {
			visible = append(visible, row)
		}
	}
	return visible, int64(len(visible)), nil
}

func (r companyScopedUserRoles) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	rows, _, err := r.List(ctx, entity, filters, limit, offset)
	return rows, err
}

// A linked cashier's assignment is a company one, which the repository lists
// only to a scope that names the company: the till's company has to reach the
// permission lookup, or the result falls back to pos_role.
func TestVerifyEmployeePIN_LinkedUsesOwnCompanyAssignment(t *testing.T) {
	base := newStubEntityRepo()
	base.data["Employee"] = map[string]map[string]any{
		"e-mgr": {"id": "e-mgr", "tenant_id": "t1", "company_id": "c1", "user_id": "u-mgr", "pos_pin_hash": mustPINHash(t, "4242"), "pos_role": "cashier"},
	}
	base.data["UserRole"] = map[string]map[string]any{
		"ur-mgr":   {"id": "ur-mgr", "auth_user_id": "u-mgr", "tenant_id": "t1", "company_id": "c1", "role_type": "manager", "is_active": true},
		"ur-other": {"id": "ur-other", "auth_user_id": "u-mgr", "tenant_id": "t1", "company_id": "c2", "role_type": "company_admin", "is_active": true},
	}
	repo := companyScopedUserRoles{base}
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u-mgr": {ID: "u-mgr", Status: "active"}}}
	deps := withAuthorization(testDeps(repo, userRepo, nil), capabilities.NewAuthorizationPort(repo, capabilities.NewAuthcorePermissionEngine()))
	svc := NewServices(deps, userRepo)
	// The caller is the till's own session, not a tenant-wide one.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "till", Role: "cashier"})

	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-mgr"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	perms := effectivePerms(t, res)
	if !perms["pos"]["admin"] {
		t.Errorf("a manager assigned in the till's company should have pos:admin, got %+v", perms["pos"])
	}
	// The assignment in another company grants nothing at this till.
	if _, leaked := perms["*"]; leaked {
		t.Errorf("another company's company_admin assignment leaked: %+v", perms["*"])
	}
}

// Security regression guard: the caller of verifyEmployeePIN is an admin/manager
// tenant session. When the target has no active UserRole, permission resolution
// must NOT inherit the CALLER's role from ctx — it must fall closed to the
// cashier's pos_role. A leak would surface the caller's platform_admin wildcard.
func TestVerifyEmployeePIN_DoesNotLeakCallerScope(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-link": {"id": "e-link", "tenant_id": "t1", "company_id": "c1", "user_id": "u-link", "pos_pin_hash": mustPINHash(t, "4242"), "pos_role": "cashier"},
	}
	// Note: no UserRole row for u-link → the real AuthorizationPort would fall
	// back to the ctx scope role unless we sanitize it first.
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u-link": {ID: "u-link", Status: "active"}}}
	deps := withAuthorization(testDeps(repo, userRepo, nil), capabilities.NewAuthorizationPort(repo, capabilities.NewAuthcorePermissionEngine()))
	svc := NewServices(deps, userRepo)
	// Caller ctx carries a platform_admin scope.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "boss", Role: "platform_admin"})

	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-link"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	perms := effectivePerms(t, res)
	if _, leaked := perms["*"]; leaked {
		t.Fatalf("caller's platform_admin wildcard leaked into cashier permissions: %+v", perms)
	}
	// Falls closed to the cashier's own pos_role grants.
	if !perms["pos"]["access"] {
		t.Errorf("expected cashier pos:access from pos_role fallback, got %+v", perms["pos"])
	}
	if perms["pos"]["admin"] {
		t.Errorf("cashier must not have pos:admin, got %+v", perms["pos"])
	}
}

func TestPermissionSliceToMap(t *testing.T) {
	got := plugincaps.PermissionSliceToMap([]string{"pos:access", "pos:view", "sale:create", "malformed", ":noRes", "noAct:"})
	if !got["pos"]["access"] || !got["pos"]["view"] || !got["sale"]["create"] {
		t.Errorf("expected pos:access/view + sale:create, got %+v", got)
	}
	if len(got) != 2 {
		t.Errorf("malformed entries must be skipped; expected 2 resources, got %d: %+v", len(got), got)
	}
}
