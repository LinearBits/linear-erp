package tickets_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsTicketsOpen(t *testing.T) {
	open := map[string]any{"status": "open", "subject": "Login"}
	if err := entitypolicy.PrepareGenericUpdate("Ticket", open, map[string]any{"subject": "Login issue"}); err != nil {
		t.Fatalf("editing an open ticket: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Ticket", open, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("expected a generic update to closed to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Ticket", map[string]any{"status": "resolved"}, map[string]any{"status": "open"}); err == nil {
		t.Fatal("expected a generic reopen to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Ticket", map[string]any{"subject": "Login", "status": "resolved"}); err == nil {
		t.Fatal("expected a generic create in resolved to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Ticket", map[string]any{"subject": "Login", "status": "active"}); err == nil {
		t.Fatal("expected a generic create in active to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Ticket", map[string]any{"subject": "Login", "status": "open"}); err != nil {
		t.Fatalf("creating an open ticket: %v", err)
	}
}
