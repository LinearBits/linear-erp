package authcore

import "testing"

func TestKbBookmarkUsesDedicatedPermissions(t *testing.T) {
	for _, resource := range []string{"KbBookmark", "kbbookmark"} {
		if got := resolveResource(resource); got != "kbbookmark" {
			t.Errorf("resolveResource(%q) = %q, want kbbookmark", resource, got)
		}
		if !HasPermission("manager", resource, ActionCreate) {
			t.Errorf("manager should create %s", resource)
		}
		if !HasPermission("manager", resource, ActionDelete) {
			t.Errorf("manager should delete %s", resource)
		}
		if !HasPermission("kb_admin", resource, ActionDelete) {
			t.Errorf("kb_admin should delete %s", resource)
		}
	}
	if HasPermission("manager", "knowledgebase", ActionDelete) {
		t.Error("bookmark deletion must not widen manager knowledgebase deletion")
	}
	if !HasPermission("viewer", "KbBookmark", ActionView) {
		t.Error("viewer should be able to load bookmarks")
	}
	if HasPermission("viewer", "KbBookmark", ActionCreate) {
		t.Error("viewer must remain read-only for bookmarks")
	}
}
