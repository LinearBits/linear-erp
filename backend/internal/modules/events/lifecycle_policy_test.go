package events_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsEventsInDraft(t *testing.T) {
	draft := map[string]any{"status": "draft", "name": "Summit"}
	if err := entitypolicy.PrepareGenericUpdate("Event", draft, map[string]any{"name": "Summit 2026"}); err != nil {
		t.Fatalf("renaming a draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Event", draft, map[string]any{"status": "published"}); err == nil {
		t.Fatal("expected a generic update to published to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Event", map[string]any{"name": "Summit", "status": "active"}); err == nil {
		t.Fatal("expected a generic create in active to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Event", map[string]any{"name": "Summit", "status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Event", map[string]any{"status": "active"}, map[string]any{"status": "completed"}); err == nil {
		t.Fatal("expected completing by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Event", map[string]any{"status": "completed"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected a completed event to stay completed")
	}
	if err := entitypolicy.PrepareGenericUpdate("Event", draft, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
}
