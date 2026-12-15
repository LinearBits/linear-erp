package performance_test

import (
	"testing"

	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
)

func TestPluginSpec(t *testing.T) {
	spec := performancetypes.PluginSpec()
	if spec.ID != "performance" {
		t.Fatalf("expected ID %q, got %q", "performance", spec.ID)
	}
	want := []struct{ name, table string }{
		{performancetypes.EntityPerformanceReview, "performance_reviews"},
		{performancetypes.EntityPerformanceGoal, "performance_goals"},
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entities = %d, want %d", len(spec.Entities), len(want))
	}
	for i, e := range spec.Entities {
		if e.Name != want[i].name || e.Table != want[i].table {
			t.Fatalf("entity[%d] = %s/%s, want %s/%s", i, e.Name, e.Table, want[i].name, want[i].table)
		}
	}
}
