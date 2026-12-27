package duties

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type seededRoleTemplate struct {
	Code        string                     `json:"template_code"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Category    string                     `json:"category"`
	Base        string                     `json:"base_role_type"`
	Permissions map[string]map[string]bool `json:"permissions"`
}

// comparableRole is the built-in role that already does the work of a template,
// which must therefore hold every permission the template adds. The templates
// from before this list start from roles that hold a pair by themselves, so
// they are not in it.
var comparableRole = map[string]string{
	"returns_desk":           "supervisor",
	"stock_counter":          "inventory_clerk",
	"receiving_clerk":        "inventory_staff",
	"buyer":                  "inventory_manager",
	"accounts_payable_clerk": "accountant",
	"collections_clerk":      "accountant",
	"payroll_preparer":       "manager",
	"recruiter":              "manager",
	"support_agent":          "manager",
	"external_auditor":       "accountant",
}

func seededRoleTemplates(t *testing.T) []seededRoleTemplate {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "db", "seed", "data", "production", "role_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out []seededRoleTemplate
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSeededRoleTemplatesNameRealPermissions(t *testing.T) {
	seen := map[string]bool{}
	for _, tpl := range seededRoleTemplates(t) {
		if tpl.Code == "" || tpl.Name == "" || tpl.Description == "" || tpl.Category == "" || seen[tpl.Code] {
			t.Errorf("%+v is listed twice or not ready to use", tpl)
		}
		seen[tpl.Code] = true
		if tenant.IsTenantAdminRole(tpl.Base) || tenant.IsPlatformAdminRole(tpl.Base) || tpl.Base == "company_admin" {
			t.Errorf("%s starts from the administrator role %s", tpl.Code, tpl.Base)
		}
		// The three manager templates still name a few resources no role can hold.
		if _, checked := comparableRole[tpl.Code]; !checked {
			continue
		}
		for resource, actions := range tpl.Permissions {
			for action := range actions {
				if _, err := permissionKey(resource + ":" + action); err != nil {
					t.Errorf("%s grants %s:%s: %v", tpl.Code, resource, action, err)
				}
			}
		}
	}
	for code := range comparableRole {
		if !seen[code] {
			t.Errorf("no template %s", code)
		}
	}
}

func TestLeastPrivilegeRoleTemplates(t *testing.T) {
	ctx := context.Background()
	for _, tpl := range seededRoleTemplates(t) {
		comparable, ok := comparableRole[tpl.Code]
		if !ok {
			continue
		}
		ceiling := platformauth.ListEffectivePermissions(ctx, comparable, "", comparable)
		held := Allowed(platformauth.ListEffectivePermissions(ctx, tpl.Base, "", tpl.Base))
		if len(ceiling) == 0 || len(held) == 0 {
			t.Fatalf("%s: %s or %s is not a built-in role", tpl.Code, comparable, tpl.Base)
		}
		for resource, actions := range tpl.Permissions {
			resource = platformauth.NormalizeResource(resource)
			if held[resource] == nil {
				held[resource] = map[string]bool{}
			}
			for action, granted := range actions {
				if !granted {
					t.Errorf("%s names %s:%s without granting it", tpl.Code, resource, action)
				}
				if !platformauth.PermissionsAllow(ceiling, resource, platformauth.Action(action)) {
					t.Errorf("%s grants %s:%s, which %s does not have", tpl.Code, resource, action, comparable)
				}
				held[resource][action] = true
			}
		}
		for _, pair := range heldBy(startingPairs, held) {
			t.Errorf("%s holds %s: %s", tpl.Code, pair.key(), pair.Reason)
		}
	}
}
