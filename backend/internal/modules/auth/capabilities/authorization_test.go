package capabilities

import (
	"context"
	"slices"
	"testing"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type captureRolePermissionEngine struct {
	roles []string
}

func (*captureRolePermissionEngine) CheckPermission(context.Context, string, string) error {
	return nil
}
func (*captureRolePermissionEngine) CheckPermissionWithLimits(
	context.Context,
	string,
	string,
) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (e *captureRolePermissionEngine) ListEffectivePermissions(
	_ context.Context,
	role, _, _ string,
) map[string]map[string]bool {
	e.roles = append(e.roles, role)
	return map[string]map[string]bool{"captured": {"view": true}}
}
func (*captureRolePermissionEngine) NormalizeAction(action string) string { return action }

// Authorize must fail closed when there is no role in context: an unauthenticated
// caller (UserID set but no resolved role/scope) is never implicitly allowed.
func TestNewAuthorizationPort_Authorize_FailsClosedWithoutRole(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	res := port.Authorize(context.Background(), plugincaps.AuthorizeRequest{UserID: "u1", Resource: "product", Action: "view"})
	if res.Allowed {
		t.Fatalf("expected fail-closed for caller without role, got Allowed=true res=%+v", res)
	}
}

// A platform_admin role resolved from the tenant scope is allowed any resource/action.
func TestNewAuthorizationPort_Authorize_AllowsPlatformAdmin(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "platform_admin"})
	res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "u1", Resource: "product", Action: "view"})
	if !res.Allowed {
		t.Fatalf("expected platform_admin to be allowed, res=%+v", res)
	}
}

// GetPermissions resolves the caller's effective permissions from the active
// UserRole row (filtered by auth_user_id + is_active) via the role registry.
func TestNewAuthorizationPort_GetPermissions(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{
		"id":           "ur1",
		"auth_user_id": "u1",
		"tenant_id":    "t1",
		"role_id":      "role-admin",
		"role_type":    "platform_admin",
		"is_active":    true,
	})
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	perms, err := port.GetPermissions(context.Background(), "u1", "t1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(perms) != 1 || perms[0] != "*:*" {
		t.Fatalf("expected platform_admin wildcard permission, got perms=%v", perms)
	}
}

func TestNewAuthorizationPort_GetPermissions_IgnoresNonEffectiveAdminRows(t *testing.T) {
	now := time.Now().UTC()
	for _, test := range []struct {
		name string
		row  map[string]any
	}{
		{name: "pending", row: map[string]any{"status": "pending"}},
		{name: "future", row: map[string]any{"status": "active", "valid_from": now.Add(time.Hour)}},
		{name: "expired", row: map[string]any{"status": "active", "expires_at": now.Add(-time.Hour)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			row := map[string]any{
				"id": "ur1", "auth_user_id": "u1", "tenant_id": "t1",
				"role_type": "platform_admin", "is_active": true,
			}
			for key, value := range test.row {
				row[key] = value
			}
			repo.Seed("UserRole", row)
			port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "viewer"})
			perms, err := port.GetPermissions(ctx, "u1", "t1")
			if err != nil {
				t.Fatal(err)
			}
			for _, permission := range perms {
				if permission == "*:*" {
					t.Fatalf("non-effective platform admin granted wildcard permissions: %v", perms)
				}
			}
		})
	}
}

func TestNewAuthorizationPort_GetPermissions_UsesSelectedCompanyOrTenantWideRole(t *testing.T) {
	now := time.Now().UTC()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{
			"id": "company-two-admin", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c2",
			"role_type": "company_admin", "status": "active", "is_active": true,
		},
		map[string]any{
			"id": "company-one-cashier", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "company-one-pending-admin", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "company_admin", "status": "pending", "is_active": true,
		},
		map[string]any{
			"id": "company-one-future-admin", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "company_admin", "status": "active", "is_active": true, "valid_from": now.Add(time.Hour),
		},
		map[string]any{
			"id": "company-one-expired-admin", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "company_admin", "status": "active", "is_active": true, "expires_at": now.Add(-time.Hour),
		},
	)
	engine := &captureRolePermissionEngine{}
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), engine)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	if _, err := port.GetPermissions(ctx, "u1", "t1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(engine.roles, []string{"cashier"}) {
		t.Fatalf("selected roles=%q, want cashier for c1", engine.roles)
	}
	engine.roles = nil

	repo.Seed("UserRole", map[string]any{
		"id": "tenant-admin", "auth_user_id": "u1", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true,
	})
	if _, err := port.GetPermissions(ctx, "u1", "t1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(engine.roles, []string{"tenant_admin", "cashier"}) {
		t.Fatalf("selected roles=%q, want tenant-wide tenant_admin and c1's cashier", engine.roles)
	}
}

func TestNewAuthorizationPort_GetPermissions_BlankCompanyUsesCanonicalLandingCompany(t *testing.T) {
	for _, test := range []struct {
		name                string
		companyTwoIsDefault bool
		wantRole            string
	}{
		{name: "explicit default", companyTwoIsDefault: true, wantRole: "company_admin"},
		// No default: the session starts where the person's strongest role is.
		{name: "strongest role without a default", wantRole: "company_admin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("UserRole",
				map[string]any{
					"id": "company-two-admin", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c2",
					"role_type": "company_admin", "status": "active", "is_active": true,
					"is_default": test.companyTwoIsDefault,
				},
				map[string]any{
					"id": "company-one-cashier", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
					"role_type": "cashier", "status": "active", "is_active": true,
				},
			)
			engine := &captureRolePermissionEngine{}
			port := NewAuthorizationPort(crud.NewCRUDPort(repo), engine)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
			if _, err := port.GetPermissions(ctx, "u1", "t1"); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(engine.roles, []string{test.wantRole}) {
				t.Fatalf("selected roles=%q, want %q", engine.roles, test.wantRole)
			}
		})
	}
}

// GetPermissions returns nil (no error) when there is nothing to resolve.
func TestNewAuthorizationPort_GetPermissions_EmptyUser(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	perms, err := port.GetPermissions(context.Background(), "", "t1")
	if err != nil || perms != nil {
		t.Fatalf("expected nil perms and nil error, got perms=%v err=%v", perms, err)
	}
}

// BWC-001: unauthenticated callers (UserID without resolved role) must never be allowed.
func TestNewAuthorizationPort_Authorize_FailsClosedWithoutAuthenticatedRole(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1"})
	res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "u1", Resource: "product", Action: "view"})
	if res.Allowed {
		t.Fatalf("expected fail-closed without role in scope, got Allowed=true res=%+v", res)
	}
}

// BWC-001: insufficient permissions fail closed rather than defaulting to allow.
func TestNewAuthorizationPort_Authorize_FailsClosedOnDeniedAction(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "viewer"})
	res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "u1", Resource: "product", Action: "delete"})
	if res.Allowed {
		t.Fatalf("expected viewer delete to be denied, got Allowed=true res=%+v", res)
	}
	if res.Reason == "" {
		t.Fatal("expected denial reason for auditability")
	}
}

func TestNewAuthorizationPort_CheckPermission_AllowsPlatformAdmin(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "platform_admin"})
	if err := port.CheckPermission(ctx, "product", plugincaps.ActionView); err != nil {
		t.Fatalf("expected platform_admin CheckPermission to allow: %v", err)
	}
}

func TestNewAuthorizationPort_CheckPermission_FailsClosedWithoutRole(t *testing.T) {
	port := NewAuthorizationPort(crud.NewCRUDPort(testutil.NewMockEntityRepository()), NewAuthcorePermissionEngine())
	if err := port.CheckPermission(context.Background(), "product", plugincaps.ActionView); err == nil {
		t.Fatal("expected CheckPermission to fail closed without role")
	}
}

// Authorize for another user (an approver) must use that user's own role,
// not the calling session's: a cashier's session cannot vouch for a manager,
// and a manager's session cannot lend its authority to a cashier id.
func TestNewAuthorizationPort_Authorize_EvaluatesRequestedUser(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{"id": "ur-mgr", "auth_user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1", "role_type": "manager", "status": "active", "is_active": true},
		map[string]any{"id": "ur-cashier", "auth_user_id": "cashier-2", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
	)
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	req := func(user string) plugincaps.AuthorizeRequest {
		return plugincaps.AuthorizeRequest{UserID: user, TenantID: "t1", CompanyID: "c1", Resource: "pos", Action: "admin"}
	}

	cashierCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	if res := port.Authorize(cashierCtx, req("mgr-1")); !res.Allowed {
		t.Fatalf("manager approver denied from a cashier session: %+v", res)
	}
	adminCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"})
	if res := port.Authorize(adminCtx, req("cashier-2")); res.Allowed {
		t.Fatal("a cashier approver was allowed because the caller is an admin")
	}
	if res := port.Authorize(adminCtx, req("stranger")); res.Allowed {
		t.Fatal("a user with no role in the tenant was allowed")
	}
	if res := port.Authorize(adminCtx, req("admin-1")); !res.Allowed {
		t.Fatalf("self check must use the session role: %+v", res)
	}
}

// In an HTTP request the caller's JWT claims are on the context, and the
// permission engine reads the role from them first. Authorize must still
// evaluate the requested user, not the caller behind the claims.
func TestNewAuthorizationPort_Authorize_EvaluatesRequestedUserOverCallerClaims(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{"id": "ur-mgr", "auth_user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1", "role_type": "manager", "status": "active", "is_active": true},
		map[string]any{"id": "ur-cashier", "auth_user_id": "cashier-2", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
		map[string]any{"id": "ur-owner", "auth_user_id": "owner-1", "tenant_id": "t1", "role_type": "tenant_admin", "status": "active", "is_active": true},
	)
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	withClaims := func(userID, role, company string) context.Context {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
		return context.WithValue(ctx, platformauth.ClaimsContextKey, &platformauth.Claims{
			UserID: userID, TenantID: "t1", CompanyID: company, Role: role,
		})
	}
	req := func(user, resource, action string) plugincaps.AuthorizeRequest {
		return plugincaps.AuthorizeRequest{UserID: user, TenantID: "t1", CompanyID: "c1", Resource: resource, Action: action}
	}

	cashier := withClaims("cashier-1", "cashier", "c1")
	for _, tc := range []struct{ user, resource, action string }{
		{"mgr-1", "pos", "admin"},
		{"mgr-1", "sale", "void"},
		{"owner-1", "pos", "admin"},
		{"owner-1", "sale", "void"},
		{"mgr-1", "return", "void"},
	} {
		if res := port.Authorize(cashier, req(tc.user, tc.resource, tc.action)); !res.Allowed {
			t.Errorf("%s denied %s:%s from a cashier session: %+v", tc.user, tc.resource, tc.action, res)
		}
	}

	admin := withClaims("admin-1", "tenant_admin", "")
	if res := port.Authorize(admin, req("cashier-2", "pos", "admin")); res.Allowed {
		t.Fatal("a cashier approver was allowed because the caller's claims are tenant_admin")
	}
	if res := port.Authorize(admin, req("cashier-2", "sale", "void")); res.Allowed {
		t.Fatal("a cashier approver was allowed to void because the caller's claims are tenant_admin")
	}
}

type claimsCapturingEngine struct {
	captureRolePermissionEngine
	claims *platformauth.Claims
}

func (e *claimsCapturingEngine) CheckPermission(ctx context.Context, _, _ string) error {
	e.claims, _ = ctx.Value(platformauth.ClaimsContextKey).(*platformauth.Claims)
	return nil
}

// A custom-role assignment without its own base_role_type inherits the role's,
// as it does at login, so custom-role approvers keep their base permissions.
func TestNewAuthorizationPort_Authorize_CustomRoleApproverInheritsBaseRole(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{
		"id": "ur-1", "auth_user_id": "shift-lead", "tenant_id": "t1", "company_id": "c1",
		"role_type": "shift_lead", "role_id": "role-1", "status": "active", "is_active": true,
	})
	repo.Seed("Role", map[string]any{"id": "role-1", "tenant_id": "t1", "base_role_type": "manager"})
	engine := &claimsCapturingEngine{}
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), engine)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	ctx = context.WithValue(ctx, platformauth.ClaimsContextKey, &platformauth.Claims{UserID: "cashier-1", TenantID: "t1", Role: "cashier"})

	if res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "shift-lead", TenantID: "t1", CompanyID: "c1", Resource: "pos", Action: "admin"}); !res.Allowed {
		t.Fatalf("denied: %+v", res)
	}
	c := engine.claims
	if c == nil || c.UserID != "shift-lead" || c.Role != "shift_lead" || c.RoleID != "role-1" || c.BaseRoleType != "manager" || c.CompanyID != "c1" {
		t.Fatalf("permission check did not run as the custom-role approver: %+v", c)
	}
}

// A system context (no caller, no role) asking about a specific user — a
// workflow run acting for its owner — is evaluated with that user's role.
func TestNewAuthorizationPort_Authorize_SystemContextEvaluatesNamedUser(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{
		"id": "ur-owner", "auth_user_id": "owner-1", "tenant_id": "t1", "company_id": "c1",
		"role_type": "manager", "status": "active", "is_active": true,
	})
	engine := &claimsCapturingEngine{}
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), engine)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "owner-1", TenantID: "t1", CompanyID: "c1", Resource: "customer", Action: "create"}); !res.Allowed {
		t.Fatalf("denied: %+v", res)
	}
	if c := engine.claims; c == nil || c.UserID != "owner-1" || c.Role != "manager" {
		t.Fatalf("check did not run as the owner: %+v", c)
	}
	if res := port.Authorize(ctx, plugincaps.AuthorizeRequest{UserID: "gone-user", TenantID: "t1", CompanyID: "c1", Resource: "customer", Action: "create"}); res.Allowed {
		t.Fatal("a user without an active role must be denied")
	}
}
