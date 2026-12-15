package assets_test

import (
	"testing"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

// TestPluginSpec verifies that the assets plugin spec is well-formed: it has a
// non-empty ID and at least one entity declared.
func TestPluginSpec(t *testing.T) {
	spec := assetstypes.PluginSpec()
	if spec.ID == "" {
		t.Fatal("PluginSpec().ID must not be empty")
	}
	if len(spec.Entities) == 0 {
		t.Fatal("PluginSpec must declare at least one entity")
	}
	for _, e := range spec.Entities {
		if e.Name == "" {
			t.Error("entity Name must not be empty")
		}
		if e.Table == "" {
			t.Errorf("entity %q: Table must not be empty", e.Name)
		}
	}
}

// TestResourceName verifies the snake_case conversion for the entities declared
// by this module.
func TestResourceName(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{assetstypes.EntityAssetCategory, "asset_category"},
	}
	for _, tc := range cases {
		got := entityplugin.ResourceName(tc.input)
		if got != tc.want {
			t.Errorf("ResourceName(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
