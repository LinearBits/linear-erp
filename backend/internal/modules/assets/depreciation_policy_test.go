package assets_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsDepreciationSchedulesDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("DepreciationSchedule", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft schedule: %v", err)
	}
	for _, status := range []string{"active", "posted"} {
		if err := entitypolicy.PrepareGenericCreate("DepreciationSchedule", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	draft := map[string]any{"status": "draft"}
	if err := entitypolicy.PrepareGenericUpdate("DepreciationSchedule", draft, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("echoing draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("DepreciationSchedule", draft, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected activating by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("DepreciationSchedule", map[string]any{"status": "active"}, map[string]any{"status": "posted"}); err == nil {
		t.Fatal("expected posting by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("DepreciationSchedule", map[string]any{"status": "posted"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected a posted schedule to stay posted")
	}
	if err := entitypolicy.CheckGenericDelete("DepreciationSchedule", map[string]any{"status": "posted"}); err == nil {
		t.Fatal("expected a posted schedule to be kept")
	}
}
