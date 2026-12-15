package authcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type roleRouteGrant struct {
	Role        string   `json:"role"`
	PageKey     string   `json:"pageKey"`
	Permissions []string `json:"permissions"`
}

type roleWhitelistRouteMatrix struct {
	Entries []roleRouteGrant `json:"entries"`
}

func productionRoleRouteMatrix(t *testing.T, root string) roleWhitelistRouteMatrix {
	t.Helper()
	readSeed := func(name string, target any) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, "backend", "db", "seed", "data", "production", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
	}
	var roles []struct {
		Code        string                     `json:"role_code"`
		Permissions map[string]map[string]bool `json:"permissions"`
	}
	var modules []struct {
		Pages []struct {
			Key        string `json:"path"`
			Permission string `json:"required_permission"`
		} `json:"pages"`
	}
	readSeed("auth/roles.json", &roles)
	readSeed("modules.json", &modules)
	var matrix roleWhitelistRouteMatrix
	for _, module := range modules {
		for _, page := range module.Pages {
			if page.Permission == "" {
				continue
			}
			// The current SDK uses a colon separator. Dotted settings keys are resources.
			ref := page.Permission
			if !strings.Contains(ref, ":") {
				ref += ":view"
			}
			resource, action, ok := parseRoutePermissionRef(ref)
			if !ok || page.Key == "" {
				t.Fatalf("invalid production route: %+v", page)
			}
			for _, role := range roles {
				grants, specific := role.Permissions[resource]
				if !specific {
					grants, specific = role.Permissions[NormalizeResource(resource)]
				}
				if !specific {
					grants, specific = role.Permissions[strings.ReplaceAll(resource, "_", "")]
				}
				if !specific {
					grants = role.Permissions["*"]
				}
				if allowed, present := grants[string(NormalizeAction(string(action)))]; allowed || (!present && (grants["*"] || grants["admin"])) {
					matrix.Entries = append(matrix.Entries, roleRouteGrant{role.Code, page.Key, []string{ref}})
				}
			}
		}
	}
	if len(matrix.Entries) == 0 {
		t.Fatal("production role and module seeds yielded no page grants")
	}
	t.Logf("checking %d production route grants for %d roles", len(matrix.Entries), len(roles))
	return matrix
}

func loadRoleWhitelistRouteMatrix(t *testing.T) roleWhitelistRouteMatrix {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	const matrixPath = "shared/rbac/role_whitelist_route_matrix.generated.json"
	path := filepath.Join(root, filepath.FromSlash(matrixPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return productionRoleRouteMatrix(t, root)
		}
		t.Fatalf("read role whitelist route matrix %q: %v (run generate-role-whitelist-route-matrix.ts)", path, err)
	}
	var matrix roleWhitelistRouteMatrix
	if err := json.Unmarshal(raw, &matrix); err != nil {
		t.Fatalf("parse role whitelist route matrix: %v", err)
	}
	if len(matrix.Entries) == 0 {
		t.Fatal("role whitelist route matrix has zero entries")
	}
	return matrix
}

func parseRoutePermissionRef(permRef string) (resource string, action Action, ok bool) {
	permRef = strings.TrimSpace(permRef)
	if permRef == "" {
		return "", "", false
	}
	if idx := strings.Index(permRef, ":"); idx >= 0 {
		res := strings.TrimSpace(permRef[:idx])
		act := strings.TrimSpace(permRef[idx+1:])
		if act == "" {
			act = string(ActionView)
		}
		return res, Action(act), res != ""
	}
	if idx := strings.Index(permRef, "."); idx >= 0 {
		res := strings.TrimSpace(permRef[:idx])
		act := strings.TrimSpace(permRef[idx+1:])
		if act == "" {
			act = string(ActionView)
		}
		return res, Action(act), res != ""
	}
	return permRef, ActionView, true
}

func roleAllowsRoutePermission(role, permRef string) bool {
	resource, action, ok := parseRoutePermissionRef(permRef)
	if !ok {
		return false
	}
	return HasPermission(role, resource, action)
}

// TestRoleWhitelistRouteMatrix ensures Go roleRegistry grants every page the
// production seed role grants (OR semantics for multi-permission routes), so a role an admin sees in the DB
// never opens a page the server then denies.
func TestRoleWhitelistRouteMatrix(t *testing.T) {
	matrix := loadRoleWhitelistRouteMatrix(t)
	var failures []string
	for _, row := range matrix.Entries {
		if len(row.Permissions) == 0 {
			continue
		}
		allowed := false
		for _, perm := range row.Permissions {
			if roleAllowsRoutePermission(row.Role, perm) {
				allowed = true
				break
			}
		}
		if !allowed {
			failures = append(failures, row.Role+" → "+row.PageKey+" ("+strings.Join(row.Permissions, " | ")+")")
		}
	}
	if len(failures) > 0 {
		limit := 40
		if len(failures) < limit {
			limit = len(failures)
		}
		t.Fatalf("Go roleRegistry denies %d seeded role route(s):\n  %s",
			len(failures), strings.Join(failures[:limit], "\n  "))
	}
}

// TestSessionPageRouteGrants pins who can open the session pages that carry a
// route permission (frontend shared/sessionNavPages.ts keeps only profile /
// getting-started / public share ungated): staff reach Dashboard and the
// company hub, POS roles reach the terminal but not the ERP dashboard, and
// customers reach the portal only.
func TestSessionPageRouteGrants(t *testing.T) {
	staff := []string{
		"tenant_admin", "owner", "company_admin", "manager", "supervisor", "sales_rep",
		"accountant", "inventory_manager", "inventory_staff", "inventory_clerk",
		"viewer", "read_only", "setup_admin", "kb_admin", "kb_editor", "kb_author", "kb_reviewer",
	}
	for _, role := range staff {
		for _, perm := range []string{"dashboard:view", "companies:view", "notifications:view"} {
			if !roleAllowsRoutePermission(role, perm) {
				t.Errorf("%s must be granted %s", role, perm)
			}
		}
	}
	for _, role := range []string{"cashier", "pos_cashier", "pos_user"} {
		for _, perm := range []string{"pos.access", "companies:view", "notifications:view"} {
			if !roleAllowsRoutePermission(role, perm) {
				t.Errorf("%s must be granted %s", role, perm)
			}
		}
		if roleAllowsRoutePermission(role, "dashboard:view") {
			t.Errorf("%s must not be granted dashboard:view (cashiers land on POS)", role)
		}
	}
	if !roleAllowsRoutePermission("customer", "portal:view") {
		t.Error("customer must be granted portal:view")
	}
	for _, perm := range []string{"dashboard:view", "companies:view", "tenants:create"} {
		if roleAllowsRoutePermission("customer", perm) {
			t.Errorf("customer must not be granted %s", perm)
		}
	}
	for _, role := range []string{"tenant_admin", "setup_admin"} {
		if !roleAllowsRoutePermission(role, "tenants:create") {
			t.Errorf("%s must be granted tenants:create (TenantOnboarding)", role)
		}
	}
	for _, role := range []string{"manager", "cashier"} {
		if roleAllowsRoutePermission(role, "tenants:create") {
			t.Errorf("%s must not be granted tenants:create", role)
		}
	}
}
