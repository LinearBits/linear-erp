package quality

import (
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// Guardrail: core ERP entities must stay registered so list/Crud paths do not 404 at the support layer.
func TestEntityRegistry_coversCoreEntities(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	names := entitypolicy.RegisteredEntityNames()
	if len(names) < 10 {
		t.Fatalf("expected substantial registry, got %d keys", len(names))
	}
	set := make(map[string]struct{}, len(names))
	for _, n := range names {
		set[n] = struct{}{}
	}
	for _, required := range []string{
		"product", "company", "tenant", "sale", "customer",
		"usersession", "cashiersession", "employee",
	} {
		if _, ok := set[required]; !ok {
			t.Errorf("missing required entity key %q in entitySupportRegistry", required)
		}
	}
}

func TestNormalizeRegistryKey_matchesEntitySupportLookup(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	raw := " Product_Variant "
	got := entitypolicy.NormalizeRegistryKey(raw)
	if got != "productvariant" {
		t.Fatalf("normalize: got %q", got)
	}
	if entitypolicy.EntitySupportStatePublic(raw) == "not_implemented_yet" {
		t.Fatal("expected product variant to be implemented in registry")
	}
}

func TestNormalizeRegistryKey_noSpacesInKeys(t *testing.T) {
	for _, n := range entitypolicy.RegisteredEntityNames() {
		if strings.ContainsAny(n, " \t\n") {
			t.Errorf("registry key %q contains whitespace", n)
		}
	}
}

func TestUserRole_filterAllowlist_survivesPluginBootstrap(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	err := entitypolicy.ValidateFilterFields("UserRole", map[string]any{
		"auth_user_id": map[string]any{"$in": []string{"u1"}},
		"is_active":    true,
		"tenant_id":    "t1",
	})
	if err != nil {
		t.Fatalf("expected bootstrap UserRole filters to pass: %v", err)
	}
	allowed := entitypolicy.AllowedFilterFields("UserRole")
	for _, field := range []string{"auth_user_id", "is_active"} {
		if !slices.Contains(allowed, field) {
			t.Fatalf("missing %q in AllowedFilterFields after bootstrap: %v", field, allowed)
		}
	}
}

func TestNotification_filterAllowlist_allowsTypeDedupFields(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	err := entitypolicy.ValidateFilterFields("Notification", map[string]any{
		"auth_user_id": "u1",
		"type":         "stock_alert",
		"entity_type":  "Product",
		"entity_id":    "bulk",
		"is_read":      false,
	})
	if err != nil {
		t.Fatalf("expected bootstrap Notification dedup filters to pass: %v", err)
	}
	allowed := entitypolicy.AllowedFilterFields("Notification")
	for _, field := range []string{"type", "entity_type", "entity_id", "is_read"} {
		if !slices.Contains(allowed, field) {
			t.Fatalf("missing %q in AllowedFilterFields after bootstrap: %v", field, allowed)
		}
	}
}

func TestEmployee_filterAllowlist_allowsUserIdLookup(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	err := entitypolicy.ValidateFilterFields("Employee", map[string]any{
		"user_id": "u1",
	})
	if err != nil {
		t.Fatalf("expected bootstrap Employee user_id filter to pass: %v", err)
	}
}

func TestReceipt_filterAllowlist_allowsSaleLookup(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	err := entitypolicy.ValidateFilterFields("Receipt", map[string]any{
		"sale_id": "sale-1",
	})
	if err != nil {
		t.Fatalf("expected bootstrap Receipt sale_id filter to pass: %v", err)
	}
}

// TestFrontendEntityListPolicy_contract validates every filter/sort key scanned from the
// tenants frontend against bootstrap allowlists. Regenerate JSON with: make gen-entity-list-policy
