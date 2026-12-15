package finance

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotMarkAnInvoiceOverdue(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("Invoice", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("Invoice", map[string]any{"status": "sent"}); err != nil {
		t.Fatalf("creating a sent invoice: %v", err)
	}
	for _, status := range []string{"overdue", "paid", "partially_paid", "voided", "closed"} {
		if err := entitypolicy.PrepareGenericCreate("Invoice", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	sent := map[string]any{"status": "sent"}
	if err := entitypolicy.PrepareGenericUpdate("Invoice", sent, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancelling a sent invoice: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Invoice", sent, map[string]any{"status": "overdue"}); err == nil {
		t.Fatal("expected marking an invoice overdue by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Invoice", sent, map[string]any{"status": "paid"}); err == nil {
		t.Fatal("expected marking an invoice paid by a direct update to fail")
	}
	overdue := map[string]any{"status": "overdue"}
	if err := entitypolicy.PrepareGenericUpdate("Invoice", overdue, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancelling an overdue invoice: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Invoice", map[string]any{"status": "cancelled"}, map[string]any{"status": "sent"}); err == nil {
		t.Fatal("expected a cancelled invoice to stay cancelled")
	}
}
