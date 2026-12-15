package service

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// stubAuthzPort implements plugincaps.AuthorizationPort plus the optional
// RolePermissionResolver extension, so pos_session cashier login can resolve a
// standalone cashier's permissions without importing platform/auth (depguard).
type stubAuthzPort struct {
	userPerms       map[string][]string                   // userID -> ["res:act", ...]
	rolePerms       map[string]map[string]map[string]bool // role -> resource -> action -> granted
	checkPermission func(context.Context, string, string) error
}

func (s stubAuthzPort) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (s stubAuthzPort) CheckPermission(ctx context.Context, resource, action string) error {
	if s.checkPermission != nil {
		return s.checkPermission(ctx, resource, action)
	}
	return nil
}
func (s stubAuthzPort) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (s stubAuthzPort) GetPermissions(_ context.Context, userID, _ string) ([]string, error) {
	return s.userPerms[userID], nil
}
func (s stubAuthzPort) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (s stubAuthzPort) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (s stubAuthzPort) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (s stubAuthzPort) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}
func (s stubAuthzPort) EffectivePermissionsForRole(_ context.Context, role, _, _ string) map[string]map[string]bool {
	return s.rolePerms[role]
}

func newServiceWithAuthz(t *testing.T, authz plugincaps.AuthorizationPort) (*service, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, stubUserLookup{})
	registry.Register(plugincaps.CapAuthorization, authz)
	deps := depstest.Complete(pluginkit.ServiceDeps{Redis: rdb, DB: integrationDB(t), JWT: newStubJWTManager(), Registry: registry})
	return NewService(deps).(*service), mr
}

func TestRbacRoleForTier(t *testing.T) {
	cases := map[string]string{
		"cashier":    types.RoleCashier,
		"":           types.RoleCashier,
		"unknown":    types.RoleCashier,
		"supervisor": types.RoleSupervisor,
		"pos_admin":  types.RolePosAdmin,
	}
	for tier, want := range cases {
		if got := rbacRoleForTier(tier); got != want {
			t.Errorf("rbacRoleForTier(%q) = %q, want %q", tier, got, want)
		}
	}
}

// A standalone cashier (no UserRole known to the authorization port) gets their
// permissions resolved from the PIN role tier via the role resolver, and they
// are returned on the CashierLogin response.
func TestCashierLogin_PopulatesEffectivePermissionsFromRoleTier(t *testing.T) {
	authz := stubAuthzPort{
		rolePerms: map[string]map[string]map[string]bool{
			types.RoleCashier: {"pos": {"access": true, "view": true}},
		},
	}
	svc, mr := newServiceWithAuthz(t, authz)
	defer mr.Close()
	ctx := adminCtx()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{RegisterID: "reg-1", CompanyID: testCompanyID, Method: DeviceLinkMethodQR})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")

	resp, err := svc.CashierLogin(ctx, CashierLoginRequest{DeviceToken: claim.DeviceToken, UserID: "user-1", PIN: "1234"}, "")
	if err != nil {
		t.Fatalf("cashier login: %v", err)
	}
	if resp.EffectivePermissions == nil || !resp.EffectivePermissions["pos"]["access"] {
		t.Fatalf("expected pos:access in effective permissions, got %+v", resp.EffectivePermissions)
	}
}

func TestCashierLogin_UsesSessionRolePermissionsForLinkedUser(t *testing.T) {
	authz := stubAuthzPort{
		userPerms: map[string][]string{"user-1": {"pos:access", "pos:admin"}},
		rolePerms: map[string]map[string]map[string]bool{types.RoleCashier: {"pos": {"access": true, "view": true}}},
	}
	svc, mr := newServiceWithAuthz(t, authz)
	defer mr.Close()
	ctx := adminCtx()

	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{RegisterID: "reg-1", CompanyID: testCompanyID, Method: DeviceLinkMethodQR})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	withPIN(t, svc, "user-1", "1234", "cashier")

	resp, err := svc.CashierLogin(ctx, CashierLoginRequest{DeviceToken: claim.DeviceToken, UserID: "user-1", PIN: "1234"}, "")
	if err != nil {
		t.Fatalf("cashier login: %v", err)
	}
	if !resp.EffectivePermissions["pos"]["access"] || resp.EffectivePermissions["pos"]["admin"] {
		t.Fatalf("expected signed cashier role permissions, got %+v", resp.EffectivePermissions)
	}
}

func TestResolveCashierEffectivePermissions_RespectsAuthorizerRestrictions(t *testing.T) {
	rolePerms := map[string]map[string]map[string]bool{
		types.RoleSupervisor: {"parkedorder": {"view": true, "create": true, "delete": true}},
	}
	authz := stubAuthzPort{
		userPerms: map[string][]string{"linked-user": {"pos:admin"}},
		rolePerms: rolePerms,
		checkPermission: func(ctx context.Context, resource, action string) error {
			scope := tenant.FromContext(ctx)
			if scope.Role != types.RoleSupervisor || scope.UserID != "linked-user" || scope.CompanyID != "device-company" {
				t.Fatalf("authorizer must receive the POS session identity and company: %+v", scope)
			}
			if resource == "parkedorder" && action == "delete" {
				return apperr.Forbidden("employee restriction")
			}
			return nil
		},
	}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authz)
	svc := &service{deps: pluginkit.ServiceDeps{Registry: registry}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "device-tenant", CompanyID: "device-company", Role: "company_admin"})
	perms := svc.resolveCashierEffectivePermissions(ctx, "linked-user", "supervisor", "device-tenant")
	if !perms["parkedorder"]["view"] || !perms["parkedorder"]["create"] || perms["parkedorder"]["delete"] {
		t.Fatalf("expected permitted supervisor parked-order grants and the employee denial: %+v", perms)
	}
	if !rolePerms[types.RoleSupervisor]["parkedorder"]["delete"] {
		t.Fatal("permission emission mutated the authorizer's role map")
	}
}
