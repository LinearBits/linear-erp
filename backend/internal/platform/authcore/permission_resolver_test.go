package authcore

import (
	"context"
	"testing"
	"time"
)

func TestNormalizeAction_Aliases(t *testing.T) {
	tests := map[string]Action{
		"read":   ActionView,
		"update": ActionEdit,
		"view":   ActionView,
		"edit":   ActionEdit,
		"post":   ActionCreate,
	}
	for in, want := range tests {
		if got := NormalizeAction(in); got != want {
			t.Fatalf("NormalizeAction(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolvePermission_SystemRole(t *testing.T) {
	subject := permissionSubject{role: "cashier", baseRoleType: "cashier"}
	res, err := ResolvePermission(context.Background(), subject, "product", ActionView)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Allowed {
		t.Fatal("expected cashier to view product")
	}
}

func TestCheckPermissionWithLimits_UsesResolvePermission(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		Role:         "cashier",
		BaseRoleType: "cashier",
	})
	limits, err := CheckPermissionWithLimits(ctx, "product", ActionView)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if limits.MaxDiscountPercent != 10 {
		t.Fatalf("expected cashier discount limit 10, got %v", limits.MaxDiscountPercent)
	}
}

func TestAssignmentLevel_Ordering(t *testing.T) {
	if AssignmentLevel("manager") >= AssignmentLevel("cashier") {
		t.Fatal("manager should outrank cashier")
	}
	if AssignmentLevel("unknown_role") != 999 {
		t.Fatalf("unknown role level = %d, want 999", AssignmentLevel("unknown_role"))
	}
}

func TestResolvePermission_CustomRoleAllow(t *testing.T) {
	loader := NewCustomRoleLoader(nil)
	SetCustomRoleLoader(loader)
	loader.mu.Lock()
	loader.cache["custom-role-1"] = &cachedRole{
		permissions: map[string]map[Action]bool{
			"product": {ActionView: true},
		},
		loadedAt: time.Now(),
	}
	loader.mu.Unlock()

	subject := permissionSubject{
		role:         "custom",
		roleID:       "custom-role-1",
		baseRoleType: "cashier",
	}
	res, err := ResolvePermission(context.Background(), subject, "product", ActionView)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Allowed {
		t.Fatal("expected custom role allow when base role also allows")
	}
}

func TestResolvePermission_CustomRoleAllowsExplicitGrantBeyondBase(t *testing.T) {
	loader := NewCustomRoleLoader(nil)
	SetCustomRoleLoader(loader)
	loader.mu.Lock()
	loader.cache["custom-role-2"] = &cachedRole{
		permissions: map[string]map[Action]bool{
			"employee": {ActionEdit: true},
		},
		loadedAt: time.Now(),
	}
	loader.mu.Unlock()

	subject := permissionSubject{
		role:         "custom",
		roleID:       "custom-role-2",
		baseRoleType: "cashier",
	}
	res, err := ResolvePermission(context.Background(), subject, "employee", ActionEdit)
	if err != nil {
		t.Fatalf("expected allow when custom role has explicit grant: %v", err)
	}
	if !res.Allowed {
		t.Fatal("expected custom explicit grant to be allowed")
	}
}

func TestVerifyAccess_CustomRoleUsesResolver(t *testing.T) {
	loader := NewCustomRoleLoader(nil)
	SetCustomRoleLoader(loader)
	loader.mu.Lock()
	loader.cache["custom-role-3"] = &cachedRole{
		permissions: map[string]map[Action]bool{
			"product": {ActionView: true},
		},
		loadedAt: time.Now(),
	}
	loader.mu.Unlock()

	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		Role:         "custom",
		RoleID:       "custom-role-3",
		BaseRoleType: "cashier",
	})
	limits, err := CheckPermissionWithLimits(ctx, "product", ActionView)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if limits.MaxDiscountPercent != 10 {
		t.Fatalf("expected cashier limits, got %+v", limits)
	}
}

func TestNormalizeAction_ReadAliasOnCustomRow(t *testing.T) {
	if got := NormalizeAction("read"); got != ActionView {
		t.Fatalf("read alias = %q, want view", got)
	}
	if got := NormalizeAction("update"); got != ActionEdit {
		t.Fatalf("update alias = %q, want edit", got)
	}
}

// BWC-001: ResolvePermission fails closed when no role is present in context.
func TestResolvePermission_FailsClosedWithoutRole(t *testing.T) {
	_, err := ResolvePermission(context.Background(), permissionSubject{}, "product", ActionView)
	if err == nil {
		t.Fatal("expected unauthorized error without role")
	}
}

// BWC-002: API key subjects require explicit scopes; missing scope is denied.
func TestResolvePermission_APIKeyRequiresMatchingScope(t *testing.T) {
	subject := permissionSubject{
		role:         "api_key",
		baseRoleType: "api_key",
		apiKeyScopes: []string{"read:stocklevel"},
	}
	res, err := ResolvePermission(context.Background(), subject, "sale", ActionView)
	if err == nil || res.Allowed {
		t.Fatalf("expected scope denial, got res=%+v err=%v", res, err)
	}

	res, err = ResolvePermission(context.Background(), subject, "inventory", ActionView)
	if err != nil || !res.Allowed {
		t.Fatalf("expected inventory read allowed via stocklevel scope, got res=%+v err=%v", res, err)
	}
}

func TestEffectivePermissionsPreserveCustomDenyOverWildcard(t *testing.T) {
	previous := getCustomRoleLoader()
	loader := NewCustomRoleLoader(nil)
	SetCustomRoleLoader(loader)
	t.Cleanup(func() { SetCustomRoleLoader(previous) })
	loader.cache["restricted-admin"] = &cachedRole{permissions: map[string]map[Action]bool{"product": {ActionEdit: false}}, loadedAt: time.Now()}
	permissions := ListEffectivePermissions(context.Background(), "custom", "restricted-admin", "company_admin")
	if granted, exists := permissions["product"]["edit"]; !exists || granted {
		t.Fatal("explicit deny must survive bootstrap wildcard permissions")
	}
	if !permissions["product"]["create"] {
		t.Fatal("unmodified base permissions must remain")
	}
	resolution, err := ResolvePermission(context.Background(), permissionSubject{role: "custom", roleID: "restricted-admin", baseRoleType: "company_admin"}, "product", ActionEdit)
	if err == nil || resolution.Allowed {
		t.Fatal("custom edit deny must also be enforced by the API")
	}
}

func TestEffectivePermissionsFailClosedWithoutCustomLoader(t *testing.T) {
	previous := getCustomRoleLoader()
	SetCustomRoleLoader(nil)
	t.Cleanup(func() { SetCustomRoleLoader(previous) })
	if got := ListEffectivePermissions(context.Background(), "custom", "restricted-admin", "company_admin"); len(got) != 0 {
		t.Fatal("custom permissions must not advertise base grants without the custom policy")
	}
}

func TestTenantAdminBootstrapExcludesPlatformSurface(t *testing.T) {
	for _, role := range []string{"tenant_admin", "company_admin", "owner", "admin"} {
		permissions := ListEffectivePermissions(context.Background(), role, "", role)
		if denied, exists := permissions["platform_admin"]["view"]; !exists || denied {
			t.Errorf("%s must explicitly deny the platform surface", role)
		}
	}
}

func TestResolvePermissionHrNavWithoutEmployeeAPI(t *testing.T) {
	ctx := context.Background()
	if !CheckPermissionForRole(ctx, "read_only", "", "read_only", "hr", ActionView) {
		t.Error("read_only should resolve hr:view for onboarding routes")
	}
	if CheckPermissionForRole(ctx, "read_only", "", "read_only", "employee", ActionView) {
		t.Error("read_only must not gain employee entity access via hr alias")
	}
}
