package catalog

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// The product list archives and restores products and offers presets that
// filter by product_type and available_in_pos; the manifest must allow both.
func TestProductCanBeArchivedAndFilteredByItsPresets(t *testing.T) {
	for _, entity := range catalogManifest.Entities {
		if entity.Name != "product" {
			continue
		}
		if entity.PolicyFlags&pluginkit.FlagArchivable == 0 {
			t.Error("product is not archivable: Archive and Restore answer 409")
		}
		if entity.PolicyFlags&pluginkit.FlagSoftDeletable == 0 {
			t.Error("product must stay soft-deletable")
		}
		for _, field := range []string{"product_type", "available_in_pos"} {
			if !slices.Contains(entity.AllowedFilterFields, field) {
				t.Errorf("product filters = %v, want %s", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("product entity not declared")
}
