package seed

import (
	"strings"
	"testing"

	platformseed "github.com/LinearBits/linear-erp/internal/platform/seed"
)

func memberRoleCheck(role map[string]any) any {
	if id, ok := role["member_id"]; ok {
		return id
	}
	return role["auth_user_id"]
}

func TestValidateUserRolesJSON_UnknownRole(t *testing.T) {
	err := validateUserRolesJSON([]map[string]any{{
		"id": "ur1", "member_id": "u1", "role_type": "not_a_real_role",
	}})
	if err == nil {
		t.Fatal("expected error for unknown role_type")
	}
	if !strings.Contains(err.Error(), "unknown role_type") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateUserRolesJSON_OK(t *testing.T) {
	err := validateUserRolesJSON([]map[string]any{{
		"id": "ur1", "member_id": "u1", "role_type": "supervisor",
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateUserRoleDuplicateDefaults(t *testing.T) {
	err := validateUserRoleDuplicateDefaults([]map[string]any{
		{"id": "ur1", "member_id": "u1", "tenant_id": "t1", "company_id": nil, "is_default": true},
		{"id": "ur2", "member_id": "u1", "tenant_id": "t1", "company_id": "c1", "is_default": true},
	})
	if err == nil {
		t.Fatal("expected duplicate default error")
	}
	if !strings.Contains(err.Error(), "is_default") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateUserRoleDuplicateDefaults([]map[string]any{
		{"id": "ur1", "member_id": "u1", "tenant_id": "t1", "company_id": nil, "is_default": true},
		{"id": "ur2", "member_id": "u1", "tenant_id": "t1", "company_id": "c1", "is_default": false},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateUserRoleDuplicateScopes(t *testing.T) {
	err := validateUserRoleDuplicateScopes([]map[string]any{
		{"id": "ur1", "member_id": "u1", "company_id": "c1", "role_type": "cashier"},
		{"id": "ur2", "member_id": "u1", "company_id": "c1", "role_type": "Cashier"},
	})
	if err == nil {
		t.Fatal("expected duplicate scope error")
	}
	if !strings.Contains(err.Error(), "duplicate scope") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateUserRoleDuplicateScopes([]map[string]any{
		{"id": "ur1", "member_id": "u1", "company_id": "c1", "role_type": "cashier"},
		{"id": "ur2", "member_id": "u1", "company_id": "c1", "role_type": "accountant"},
		{"id": "ur3", "member_id": "u1", "company_id": "c2", "role_type": "cashier"},
	}); err != nil {
		t.Fatalf("several roles in one company should be accepted: %v", err)
	}
}

func TestValidateUserRoleCoverage(t *testing.T) {
	users := []map[string]any{
		{"id": "u1", "email": "a@b.com", "role_type": "cashier"},
		{"id": "u2", "email": "c@d.com", "role_type": "none"},
	}
	roles := []map[string]any{
		{"id": "ur1", "member_id": "u1", "role_type": "cashier"},
		{"id": "ur2", "member_id": "u2", "role_type": "read_only"},
	}
	if err := validateUserRoleCoverage(users, roles); err != nil {
		t.Fatal(err)
	}

	err := validateUserRoleCoverage(
		[]map[string]any{{"id": "u3", "email": "orphan@b.com", "role_type": "viewer"}},
		nil,
	)
	if err == nil {
		t.Fatal("expected orphan user error")
	}
	if !strings.Contains(err.Error(), "u3") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDevelopmentProfileUserRoleSeedIntegrity(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)
	users, err := loadAllUsers(root, DefaultSeedProfile)
	if err != nil {
		t.Fatalf("load users: %v", err)
	}
	roles, err := loadAllUserRoles(root, DefaultSeedProfile)
	if err != nil {
		t.Fatalf("load user_roles: %v", err)
	}
	if err := validateUserRolesJSON(roles); err != nil {
		t.Fatal(err)
	}
	if err := validateUserRoleDuplicateScopes(roles); err != nil {
		t.Fatal(err)
	}
	if err := validateUserRoleDuplicateDefaults(roles); err != nil {
		t.Fatal(err)
	}
	if err := validateUserRoleCoverage(users, roles); err != nil {
		t.Fatal(err)
	}
	var ahmedTenantAdmin bool
	for _, role := range roles {
		if memberRoleCheck(role) == platformseed.DevAhmedManagerUserUUID &&
			role["role_type"] == "tenant_admin" && role["company_id"] == nil {
			ahmedTenantAdmin = true
			break
		}
	}
	if !ahmedTenantAdmin {
		t.Fatalf("development login contract requires canonical user %s to hold tenant_admin at tenant scope", platformseed.DevAhmedManagerUserUUID)
	}
}
