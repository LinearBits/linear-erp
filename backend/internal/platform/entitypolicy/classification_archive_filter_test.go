package entitypolicy

import (
	"reflect"
	"testing"
)

func init() {
	Register("product", Behavior{Archivable: true})
	Register("taxrule", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	Register("discount", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	Register("promotion", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	Register("returnitem", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: false})
	Register("systemsetting", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: false})
}

func TestNormalizeEntity(t *testing.T) {
	t.Parallel()
	if got := NormalizeEntity("  Product_Variant "); got != "productvariant" {
		t.Fatalf("got %q", got)
	}
}

func TestApplyDefaultArchivedFilter_injectsFalseForProduct(t *testing.T) {
	t.Parallel()
	f := ApplyDefaultArchivedFilter("Product", map[string]any{"status": "active"})
	if f["archived"] != false {
		t.Fatalf("got %#v", f)
	}
}

func TestOmitIncludeArchivedFilter(t *testing.T) {
	t.Parallel()
	in := map[string]any{"include_archived": true, "a": 1}
	out := omitIncludeArchivedFilter(in)
	if _, ok := out["include_archived"]; ok {
		t.Fatal("expected key stripped")
	}
	if !reflect.DeepEqual(in, map[string]any{"include_archived": true, "a": 1}) {
		t.Fatal("caller map should not be mutated when returning new map")
	}
}

func TestRegistryCriticalBehaviors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		entity        string
		tenantScoped  bool
		companyScoped bool
		archivable    bool
	}{
		{entity: "returnitem", tenantScoped: true, companyScoped: true, archivable: false},
		{entity: "systemsetting", tenantScoped: true, companyScoped: true, archivable: false},
		{entity: "taxrule", tenantScoped: true, companyScoped: true, archivable: true},
		{entity: "discount", tenantScoped: true, companyScoped: true, archivable: true},
		{entity: "promotion", tenantScoped: true, companyScoped: true, archivable: true},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.entity, func(t *testing.T) {
			t.Parallel()
			behavior := GetBehavior(tc.entity)
			if behavior.TenantScoped != tc.tenantScoped {
				t.Fatalf("TenantScoped for %s = %v; want %v", tc.entity, behavior.TenantScoped, tc.tenantScoped)
			}
			if behavior.CompanyScoped != tc.companyScoped {
				t.Fatalf("CompanyScoped for %s = %v; want %v", tc.entity, behavior.CompanyScoped, tc.companyScoped)
			}
			if behavior.Archivable != tc.archivable {
				t.Fatalf("Archivable for %s = %v; want %v", tc.entity, behavior.Archivable, tc.archivable)
			}
		})
	}
}
