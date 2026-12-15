package hr

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotMoveLeaveRequest(t *testing.T) {
	for _, status := range []string{"pending", "approved", "rejected", "cancelled"} {
		if err := entitypolicy.PrepareGenericCreate("LeaveRequest", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	pending := map[string]any{"status": "pending"}
	if err := entitypolicy.PrepareGenericUpdate("LeaveRequest", pending, map[string]any{"status": "pending"}); err != nil {
		t.Fatalf("echoing pending: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("LeaveRequest", pending, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("LeaveRequest", map[string]any{"status": "approved"}, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling approved leave by a direct update to fail")
	}
}
