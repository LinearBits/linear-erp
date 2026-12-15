package entitywire

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestManifestEntities_wiresListPolicyFromManifest(t *testing.T) {
	manifest := pluginkit.New("testwire").
		Title("Test Wire").
		EntityWithListPolicy("notification", "notifications", pluginkit.FlagStandardIsolation, []string{
			"auth_user_id", "is_read",
		}, nil).
		Build()

	ManifestEntities([]pluginkit.Manifest{manifest})

	err := entitypolicy.ValidateFilterFields("Notification", map[string]any{
		"auth_user_id": "u1",
		"is_read":      false,
	})
	if err != nil {
		t.Fatalf("expected manifest-wired filter allowlist: %v", err)
	}

	allowed := entitypolicy.AllowedFilterFields("Notification")
	for _, field := range []string{"auth_user_id", "is_read", "tenant_id"} {
		if !slices.Contains(allowed, field) {
			t.Fatalf("missing %q in Notification AllowedFilterFields: %v", field, allowed)
		}
	}
}

func TestManifestEntities_CompanyIsNotCompanyScoped(t *testing.T) {
	manifest := pluginkit.New("system").
		Title("System").
		EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped|pluginkit.FlagArchivable|pluginkit.FlagDefaultActive).
		Build()

	ManifestEntities([]pluginkit.Manifest{manifest})

	behavior := entitypolicy.GetBehavior("company")
	if behavior.CompanyScoped {
		t.Fatal("company entity must not inject company_id filters (companies table has no company_id column)")
	}
	if !behavior.TenantScoped {
		t.Fatal("company entity must remain tenant-scoped")
	}
}

func TestManifestEntitiesInto_UsesProvidedRegistry(t *testing.T) {
	defaultRegistry := entityregistry.DefaultRegistry()
	originalDefault := defaultRegistry.GetAll()
	customRegistry := entityregistry.NewRegistry()

	manifest := pluginkit.New("customreg").
		Title("Custom Registry").
		EntityWithPolicy("custom_entity", "custom_entities", pluginkit.FlagStandardIsolation).
		Build()

	ManifestEntitiesInto([]pluginkit.Manifest{manifest}, customRegistry)

	if _, ok := customRegistry.Get("custom_entity"); !ok {
		t.Fatal("expected custom registry to receive entity definition")
	}
	if _, ok := defaultRegistry.Get("custom_entity"); ok {
		t.Fatal("default registry should not be mutated when a custom registry is provided")
	}
	if len(defaultRegistry.GetAll()) != len(originalDefault) {
		t.Fatal("default registry size changed unexpectedly")
	}
}
