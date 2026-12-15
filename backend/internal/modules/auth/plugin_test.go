package auth

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestAuthManifest_PlatformIdentityEntitiesAreGlobalReadableTenantScoped(t *testing.T) {
	want := map[string]bool{"user": false, "userrole": false}
	for _, entity := range authManifest.Entities {
		if _, ok := want[entity.Name]; !ok {
			continue
		}
		if entity.PolicyFlags&pluginkit.FlagTenantScoped == 0 {
			t.Fatalf("expected %s to remain tenant-scoped", entity.Name)
		}
		if entity.PolicyFlags&pluginkit.FlagGlobal == 0 {
			t.Fatalf("expected %s to be global-readable", entity.Name)
		}
		want[entity.Name] = true
	}
	for entity, seen := range want {
		if !seen {
			t.Fatalf("expected auth manifest to declare %s", entity)
		}
	}
}

func TestAuthManifest_GenericUserCreateContract(t *testing.T) {
	for _, entity := range authManifest.Entities {
		if entity.Name != "user" {
			continue
		}
		if len(entity.RequiredFields) != 1 || entity.RequiredFields[0] != "email" {
			t.Fatalf("user required fields = %v, want [email]", entity.RequiredFields)
		}
		if entity.DefaultStatus != "active" {
			t.Fatalf("user default status = %q, want active", entity.DefaultStatus)
		}
		return
	}
	t.Fatal("user entity missing from auth manifest")
}

func TestAuthManifest_GenericUserRoleWritesAreReadOnly(t *testing.T) {
	for _, entity := range authManifest.Entities {
		if entity.Name == "userrole" {
			if !entity.ReadOnly {
				t.Fatal("userrole generic writes must stay disabled; role assignment belongs to RBAC services")
			}
			return
		}
	}
	t.Fatal("userrole entity missing from auth manifest")
}

func TestAuthManifest_RoleGrantFieldsAreRestricted(t *testing.T) {
	want := map[string]bool{
		"permissions": false, "is_system_role": false, "page_access": false, "module_access": false, "restrictions": false,
	}
	for _, entity := range authManifest.Entities {
		if entity.Name != "role" {
			continue
		}
		for _, field := range entity.RestrictedFields {
			if _, ok := want[field]; ok {
				want[field] = true
			}
		}
		for field, seen := range want {
			if !seen {
				t.Fatalf("role restricted fields = %v, missing %s", entity.RestrictedFields, field)
			}
		}
		return
	}
	t.Fatal("role entity missing from auth manifest")
}

// The custom-role functions read and write grants through the entity
// repository, which resolves declared entities only. The declaration also
// serves the entity on the generic API: it stays read-only and tenant-exact.
// role_permissions has no company_id, and FlagGlobal would hand a tenant-less
// operator every tenant's grants.
func TestAuthManifest_RolePermissionIsDeclaredReadOnlyAndTenantExact(t *testing.T) {
	registry := entityregistry.NewRegistry()
	entitywire.ManifestEntitiesInto([]pluginkit.Manifest{authManifest}, registry)
	if table, ok := registry.GetTableName("RolePermission"); !ok || table != "role_permissions" {
		t.Fatalf("RolePermission resolves to %q (declared=%v), want role_permissions", table, ok)
	}
	for _, entity := range authManifest.Entities {
		if entity.Name != "rolepermission" {
			continue
		}
		if !entity.ReadOnly {
			t.Fatal("rolepermission generic writes must stay disabled; the custom-role functions own grants")
		}
		if entity.PolicyFlags != pluginkit.FlagTenantScoped {
			t.Fatalf("rolepermission policy flags=%v, want tenant scope only", entity.PolicyFlags)
		}
		return
	}
	t.Fatal("rolepermission entity missing from auth manifest")
}

func TestAuthManifest_GenericRoleTemplateWritesAreReadOnly(t *testing.T) {
	for _, entity := range authManifest.Entities {
		if entity.Name == "roletemplate" {
			if !entity.ReadOnly {
				t.Fatal("roletemplate generic writes must stay disabled; role functions own permission grants")
			}
			if entity.PolicyFlags&pluginkit.FlagGlobal == 0 {
				t.Fatal("roletemplate must expose platform-seeded templates")
			}
			return
		}
	}
	t.Fatal("roletemplate entity missing from auth manifest")
}

func TestAuthManifest_GenericUserSessionWritesAreReadOnlyAndScoped(t *testing.T) {
	for _, entity := range authManifest.Entities {
		if entity.Name != "usersession" {
			continue
		}
		if !entity.ReadOnly {
			t.Fatal("usersession generic writes must stay disabled; session revocation belongs to auth services")
		}
		if entity.PolicyFlags&pluginkit.FlagTenantScoped == 0 || entity.PolicyFlags&pluginkit.FlagCompanyScoped == 0 {
			t.Fatalf("usersession policy flags=%v, want tenant and company scope", entity.PolicyFlags)
		}
		return
	}
	t.Fatal("usersession entity missing from auth manifest")
}
