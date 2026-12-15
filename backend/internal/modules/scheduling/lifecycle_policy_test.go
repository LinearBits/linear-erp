package scheduling

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsSchedulesAndShiftsDraft(t *testing.T) {
	for _, entity := range []string{"Schedule", "Shift"} {
		if err := entitypolicy.PrepareGenericCreate(entity, map[string]any{"status": "draft"}); err != nil {
			t.Fatalf("creating a draft %s: %v", entity, err)
		}
		for _, status := range []string{"published", "cancelled"} {
			if err := entitypolicy.PrepareGenericCreate(entity, map[string]any{"status": status}); err == nil {
				t.Fatalf("expected a generic create of %s as %s to fail", entity, status)
			}
		}
		draft := map[string]any{"status": "draft"}
		if err := entitypolicy.PrepareGenericUpdate(entity, draft, map[string]any{"status": "draft"}); err != nil {
			t.Fatalf("echoing draft %s: %v", entity, err)
		}
		if err := entitypolicy.PrepareGenericUpdate(entity, draft, map[string]any{"status": "published"}); err == nil {
			t.Fatalf("expected publishing %s by a direct update to fail", entity)
		}
		published := map[string]any{"status": "published"}
		if err := entitypolicy.PrepareGenericUpdate(entity, published, map[string]any{"name": "Week"}); err != nil {
			t.Fatalf("editing a published %s without a status: %v", entity, err)
		}
		if err := entitypolicy.PrepareGenericUpdate(entity, published, map[string]any{"status": "cancelled"}); err == nil {
			t.Fatalf("expected cancelling %s by a direct update to fail", entity)
		}
		if err := entitypolicy.CheckGenericDelete(entity, published); err == nil {
			t.Fatalf("expected deleting a published %s to fail", entity)
		}
		if err := entitypolicy.CheckGenericDelete(entity, map[string]any{"status": "cancelled"}); err == nil {
			t.Fatalf("expected deleting a cancelled %s to fail", entity)
		}
		if err := entitypolicy.CheckGenericDelete(entity, draft); err != nil {
			t.Fatalf("deleting a draft %s: %v", entity, err)
		}
	}
}
