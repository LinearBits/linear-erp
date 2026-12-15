package catalog

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestCatalogManifestProductLifecycle(t *testing.T) {
	t.Parallel()
	var found bool
	for _, e := range catalogManifest.Entities {
		if e.Name != "product" {
			continue
		}
		found = true
		// A product is active (is_active) or archived; it has no status column.
		if e.DefaultStatus != "" || len(e.AllowedStatuses) != 0 {
			t.Fatalf("product must not declare statuses, got %q %#v", e.DefaultStatus, e.AllowedStatuses)
		}
		hasName := false
		for _, f := range e.RequiredFields {
			if f == "name" {
				hasName = true
			}
		}
		if !hasName {
			t.Fatalf("RequiredFields = %#v, want name", e.RequiredFields)
		}
	}
	if !found {
		t.Fatal("product entity missing from catalog manifest")
	}
}

func TestCatalogManifestPriceHistoryIsReadOnly(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "pricehistory" {
			continue
		}
		if !entity.ReadOnly {
			t.Fatal("price history must be read-only")
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("price history must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("pricehistory entity missing from catalog manifest")
}

func TestCatalogManifestAttributeHasNoStatus(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "productattribute" {
			continue
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("attribute must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		found := map[string]bool{"attribute_name": false, "attribute_code": false}
		for _, field := range entity.RequiredFields {
			if _, ok := found[field]; ok {
				found[field] = true
			}
		}
		for field, ok := range found {
			if !ok {
				t.Fatalf("required %#v missing %q", entity.RequiredFields, field)
			}
		}
		return
	}
	t.Fatal("productattribute entity missing from catalog manifest")
}

func TestCatalogManifestUnitHasNoStatus(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "unitofmeasure" {
			continue
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("unit must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		if entity.PolicyFlags&pluginkit.FlagArchivable == 0 {
			t.Fatal("unit must be archivable")
		}
		if entity.PolicyFlags&pluginkit.FlagGlobal == 0 {
			t.Fatal("unit must expose platform-seeded rows")
		}
		found := map[string]bool{"is_active": false, "uom_type": false}
		for _, field := range entity.AllowedFilterFields {
			if _, ok := found[field]; ok {
				found[field] = true
			}
		}
		for field, ok := range found {
			if !ok {
				t.Fatalf("unit filters %v missing %q", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("unitofmeasure entity missing from catalog manifest")
}

func TestCatalogManifestBrandHasNoStatus(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "brand" {
			continue
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("brand must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		if entity.PolicyFlags&pluginkit.FlagArchivable == 0 {
			t.Fatal("brand must be archivable")
		}
		found := false
		for _, field := range entity.AllowedFilterFields {
			if field == "is_active" {
				found = true
			}
		}
		if !found {
			t.Fatalf("brand filters %v missing is_active", entity.AllowedFilterFields)
		}
		return
	}
	t.Fatal("brand entity missing from catalog manifest")
}

func TestCatalogManifestCategoryHasNoStatus(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "category" {
			continue
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("category must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		found := map[string]bool{"is_active": false, "parent_id": false}
		for _, field := range entity.AllowedFilterFields {
			if _, ok := found[field]; ok {
				found[field] = true
			}
		}
		for field, ok := range found {
			if !ok {
				t.Fatalf("category filters %v missing %q", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("category entity missing from catalog manifest")
}

func TestCatalogManifestProductVariantCreateContract(t *testing.T) {
	t.Parallel()
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "productvariant" {
			continue
		}
		want := map[string]bool{"product_id": false, "name": false, "sku": false}
		for _, field := range entity.RequiredFields {
			if _, ok := want[field]; ok {
				want[field] = true
			}
		}
		for field, found := range want {
			if !found {
				t.Fatalf("ProductVariant required fields %v missing %q", entity.RequiredFields, field)
			}
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("product variant must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("productvariant entity missing from catalog manifest")
}

func TestAttributesCanBeSortedByName(t *testing.T) {
	for _, e := range catalogManifest.Entities {
		if e.Name != "productattribute" {
			continue
		}
		if !slices.Contains(e.AllowedSortFields, "attribute_name") {
			t.Fatalf("attribute sorts = %v, want attribute_name", e.AllowedSortFields)
		}
		return
	}
	t.Fatal("productattribute entity not declared")
}
