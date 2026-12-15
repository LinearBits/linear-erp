package memberships

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteStartsMembersActive(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("Member", map[string]any{"status": "active"}); err != nil {
		t.Fatalf("creating an active member: %v", err)
	}
	for _, status := range []string{"pending", "inactive", "suspended"} {
		if err := entitypolicy.PrepareGenericCreate("Member", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("Member", map[string]any{"status": "pending"}, map[string]any{"status": "inactive"}); err != nil {
		t.Fatalf("keeping a member pending or inactive: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Member", map[string]any{"status": "pending"}, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected activating by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Member", map[string]any{"status": "active"}, map[string]any{"status": "inactive"}); err == nil {
		t.Fatal("expected leaving active by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Member", map[string]any{"status": "active"}, map[string]any{"status": "suspended"}); err == nil {
		t.Fatal("expected suspending by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Member", map[string]any{"status": "suspended"}, map[string]any{"status": "pending"}); err == nil {
		t.Fatal("expected reopening a suspended member by a direct update to fail")
	}
}

// A member is master data: archiving hides it in any status, unlike a delete.
func TestMemberArchivesInAnyStatus(t *testing.T) {
	for _, status := range []string{"pending", "active", "inactive", "suspended"} {
		if err := entitypolicy.CheckGenericArchive("Member", map[string]any{"status": status}); err != nil {
			t.Fatalf("archiving a %s member: %v", status, err)
		}
	}
	if err := entitypolicy.CheckGenericDelete("Member", map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected deleting an active member to fail")
	}
}
