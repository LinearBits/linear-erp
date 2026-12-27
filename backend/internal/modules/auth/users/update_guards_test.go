package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// accountRepo serves fixed accounts and says whether another admin exists.
type accountRepo struct {
	*fakeUsers
	accounts    map[string]*types.User
	otherAdmins bool
	// adminsByRole, when set, answers HasOtherActiveAdmin from the active
	// admins' roles instead of otherAdmins.
	adminsByRole map[string]string
}

func (r *accountRepo) FindByID(_ context.Context, id string) (*types.User, error) {
	if u, ok := r.accounts[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, types.ErrUserNotFound
}

func (r *accountRepo) HasOtherActiveAdmin(_ context.Context, _, userID string, tenantWide bool) (bool, error) {
	if r.adminsByRole == nil {
		return r.otherAdmins, nil
	}
	for id, role := range r.adminsByRole {
		if id != userID && (role == "tenant_admin" || (!tenantWide && role == "company_admin")) {
			return true, nil
		}
	}
	return false, nil
}

func (r *accountRepo) UpdateStatus(_ context.Context, u *types.User) error {
	r.accounts[u.ID].Status = u.Status
	return nil
}

func (r *accountRepo) Update(_ context.Context, u *types.User) error {
	if _, ok := r.accounts[u.ID]; !ok {
		return types.ErrUserNotFound
	}
	cp := *u
	r.accounts[u.ID] = &cp
	return nil
}

func guardService(t *testing.T, otherAdmins bool) (*Service, context.Context) {
	repo := &accountRepo{
		fakeUsers: &fakeUsers{rolesByUserID: map[string]string{"owner": "tenant_admin", "admin-2": "company_admin", "peer": "tenant_admin", "cashier": "cashier"}},
		accounts: map[string]*types.User{
			"owner":   {ID: "owner", TenantID: "t1", Email: "owner@example.com", Status: "active"},
			"admin-2": {ID: "admin-2", TenantID: "t1", Email: "admin2@example.com", Status: "active"},
			"peer":    {ID: "peer", TenantID: "t1", Email: "peer@example.com", Status: "active"},
		},
		otherAdmins: otherAdmins,
	}
	svc := newTestService(t, Deps{Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "owner", Role: "tenant_admin"})
	return svc, ctx
}

// A signed-in session must not take over its own account: no password set
// without the current one, no email change without it, no status change.
func TestUpdateUser_SelfEditsNeedTheCurrentPassword(t *testing.T) {
	svc, ctx := guardService(t, true)
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Password: "Brand-New-Pass-1"}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("own password via updateUser: err = %v, want 422", err)
	}
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Email: "thief@example.com"}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("own email without current password: err = %v, want 422", err)
	}
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Email: "thief@example.com", CurrentPassword: "wrong"}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("own email with a wrong password: err = %v, want 422", err)
	}
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Status: "inactive"}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("own status: err = %v, want 422", err)
	}
}

func TestUpdateUser_StatusRules(t *testing.T) {
	svc, ctx := guardService(t, false)
	if _, err := svc.UpdateUser(ctx, "admin-2", types.UpdateUserRequest{Status: "on-vacation"}); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("unknown status: err = %v, want 422", err)
	}
	if _, err := svc.UpdateUser(ctx, "admin-2", types.UpdateUserRequest{Status: "inactive"}); !apperr.IsConflict(err) {
		t.Fatalf("deactivating the last admin: err = %v, want conflict", err)
	}
}

// Closing an account, reopening it or re-linking it to another employee
// record decides who signs in and as whom: an equal-rank peer cannot do it,
// and nobody changes their own role.
func TestUpdateUser_PeersAndOwnRole(t *testing.T) {
	svc, ctx := guardService(t, true)
	if _, err := svc.UpdateUser(ctx, "peer", types.UpdateUserRequest{Status: "inactive"}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("deactivating an equal-rank peer: err = %v, want 403", err)
	}
	other := "emp-other"
	if _, err := svc.UpdateUser(ctx, "peer", types.UpdateUserRequest{EmployeeID: &other}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("re-linking an equal-rank peer: err = %v, want 403", err)
	}
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Role: "owner"}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("changing one's own role: err = %v, want 403", err)
	}
	if _, err := svc.UpdateUser(ctx, "nobody", types.UpdateUserRequest{FullName: "X"}); !apperr.IsNotFound(err) {
		t.Fatalf("unknown user: err = %v, want not found", err)
	}
}

func TestResetUserMFA_NotOnOwnAccount(t *testing.T) {
	svc, ctx := guardService(t, true)
	if err := svc.ResetUserMFA(ctx, "owner"); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("own MFA reset: err = %v, want 422", err)
	}
	if err := svc.ResetUserMFA(ctx, "missing"); !apperr.IsNotFound(err) {
		t.Fatalf("unknown user: err = %v, want not found", err)
	}
}

// A session may not re-link its own account to another employee record: the
// link carries that record's till role and badge, and an administrator sets it.
func TestUpdateUser_SelfCannotRelinkEmployee(t *testing.T) {
	svc, ctx := guardService(t, true)
	other := "emp-manager"
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{EmployeeID: &other}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("own employee re-link: err = %v, want 403", err)
	}
}

// The till role given at creation obeys the same hierarchy as on update.
func TestCreateUserWithDetails_PosRoleAboveCallerRefused(t *testing.T) {
	svc, _ := guardService(t, true)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager"})
	posRole := "company_admin"
	_, err := svc.CreateUserWithDetails(ctx, types.CreateUserWithDetailsRequest{
		Email: "new@example.com", Password: "Strong-Pass-2026!", Role: "cashier", PosRole: &posRole, CompanyID: "c1",
	})
	if apperr.HTTPStatus(err) != 403 {
		t.Fatalf("pos_role above the caller: err = %v, want 403", err)
	}
}

// Whoever gives a role above their own reads what to do, not an error code.
func TestARoleAboveTheCallersIsRefusedInPlainWords(t *testing.T) {
	svc, owner := guardService(t, true)
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "manager"})
	above := "platform_admin"
	account := types.CreateUserWithDetailsRequest{Email: "new@example.com", Password: "Strong-Pass-2026!", Role: "cashier", CompanyID: "c1"}
	create := func(change func(*types.CreateUserWithDetailsRequest)) error {
		req := account
		change(&req)
		_, err := svc.CreateUserWithDetails(manager, req)
		return err
	}
	update := func(req types.UpdateUserRequest) error {
		_, err := svc.UpdateUser(owner, "admin-2", req)
		return err
	}
	for name, err := range map[string]error{
		"a new account's role":        create(func(r *types.CreateUserWithDetailsRequest) { r.Role = above }),
		"a new account's till role":   create(func(r *types.CreateUserWithDetailsRequest) { r.PosRole = &above }),
		"a new account's kind of job": create(func(r *types.CreateUserWithDetailsRequest) { r.RoleType = above }),
		"an account's role":           update(types.UpdateUserRequest{Role: above}),
		"an account's till role":      update(types.UpdateUserRequest{PosRole: &above}),
		"an account's kind of job":    update(types.UpdateUserRequest{RoleType: above}),
	} {
		if apperr.HTTPStatus(err) != 403 || apperr.ClientMessage(err) != "you can only give people roles below your own; ask somebody with a higher role" {
			t.Errorf("%s: %d %q", name, apperr.HTTPStatus(err), apperr.ClientMessage(err))
		}
	}
}

// A reset link is sent only for an account the caller ranks above (or their own).
func TestAssertCanManageCredentials(t *testing.T) {
	svc, ctx := guardService(t, true)
	if err := svc.AssertCanManageCredentials(ctx, "peer"); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("equal-rank peer: err = %v, want 403", err)
	}
	if err := svc.AssertCanManageCredentials(ctx, "admin-2"); err != nil {
		t.Fatalf("lower-ranked account: %v", err)
	}
	if err := svc.AssertCanManageCredentials(ctx, "owner"); err != nil {
		t.Fatalf("own account: %v", err)
	}
	if err := svc.AssertCanManageCredentials(ctx, "nobody"); !apperr.IsNotFound(err) {
		t.Fatalf("unknown user: err = %v, want not found", err)
	}
}

// A company admin cannot stand in for the workspace's last tenant admin: it
// cannot manage the workspace's users, companies or roles.
func TestUpdateUser_LastTenantAdminNeedsAnotherWorkspaceAdmin(t *testing.T) {
	setup := func(admins map[string]string) (*Service, context.Context) {
		repo := &accountRepo{
			fakeUsers: &fakeUsers{rolesByUserID: map[string]string{"owner": "tenant_admin", "admin-2": "company_admin", "peer": "tenant_admin"}},
			accounts: map[string]*types.User{
				"owner":   {ID: "owner", TenantID: "t1", Email: "owner@example.com", Status: "active"},
				"admin-2": {ID: "admin-2", TenantID: "t1", Email: "admin2@example.com", Status: "active"},
				"peer":    {ID: "peer", TenantID: "t1", Email: "peer@example.com", Status: "active"},
			},
			adminsByRole: admins,
		}
		svc := newTestService(t, Deps{Users: repo})
		return svc, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "operator", Role: "platform_admin"})
	}

	svc, ctx := setup(map[string]string{"owner": "tenant_admin", "admin-2": "company_admin"})
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Status: "inactive"}); !apperr.IsConflict(err) {
		t.Fatalf("deactivating the last tenant admin while a company admin remains: err = %v, want conflict", err)
	}
	if _, err := svc.UpdateUser(ctx, "admin-2", types.UpdateUserRequest{Status: "inactive"}); err != nil {
		t.Fatalf("deactivating a company admin while a tenant admin remains: err = %v", err)
	}

	svc, ctx = setup(map[string]string{"owner": "tenant_admin", "peer": "tenant_admin"})
	if _, err := svc.UpdateUser(ctx, "owner", types.UpdateUserRequest{Status: "inactive"}); err != nil {
		t.Fatalf("deactivating one of two tenant admins: err = %v", err)
	}
}
