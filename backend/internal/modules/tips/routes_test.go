package tips_test

import (
	"slices"
	"testing"

	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
)

func TestPluginSpec(t *testing.T) {
	spec := tipstypes.PluginSpec()
	if spec.ID != "tips" {
		t.Fatalf("expected ID %q, got %q", "tips", spec.ID)
	}
	if len(spec.Entities) != 1 {
		t.Fatalf("entities = %d, want 1", len(spec.Entities))
	}
	e := spec.Entities[0]
	if e.Name != tipstypes.EntityTipEntry || e.Table != "tip_entries" {
		t.Fatalf("entity = %s/%s, want TipEntry/tip_entries", e.Name, e.Table)
	}
	if !e.ReadOnly {
		t.Fatal("TipEntry must be read-only through generic CRUD")
	}
	if len(spec.Functions) != 1 || spec.Functions[0] != "payoutTips" {
		t.Fatalf("functions = %v, want [payoutTips]", spec.Functions)
	}
	// The Tips report filters on these; a filter outside the list is a 400.
	for _, field := range []string{"employee_id", "tip_date", "voided"} {
		if !slices.Contains(e.AllowedFilterFields, field) {
			t.Fatalf("TipEntry filters = %v, want %s", e.AllowedFilterFields, field)
		}
	}
}
