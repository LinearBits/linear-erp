package ticketing_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsIssuedTicketsIssued(t *testing.T) {
	issued := map[string]any{"status": "issued", "ticket_code": "ABC"}
	if err := entitypolicy.PrepareGenericUpdate("IssuedTicket", issued, map[string]any{"name": "Door"}); err != nil {
		t.Fatalf("editing an issued ticket: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("IssuedTicket", issued, map[string]any{"status": "checked_in"}); err == nil {
		t.Fatal("expected a generic check-in to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("IssuedTicket", issued, map[string]any{"status": "voided"}); err == nil {
		t.Fatal("expected a generic void to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("IssuedTicket", map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected a generic create in draft to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("IssuedTicket", map[string]any{"status": "issued"}); err != nil {
		t.Fatalf("creating an issued ticket: %v", err)
	}
}
