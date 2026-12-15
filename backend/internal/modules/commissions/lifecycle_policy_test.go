package commissions_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsCommissionEntriesPending(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("CommissionEntry", map[string]any{"status": "pending"}); err != nil {
		t.Fatalf("creating a pending entry: %v", err)
	}
	for _, status := range []string{"draft", "approved", "paid", "voided", "active"} {
		if err := entitypolicy.PrepareGenericCreate("CommissionEntry", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	pending := map[string]any{"status": "pending"}
	if err := entitypolicy.PrepareGenericUpdate("CommissionEntry", pending, map[string]any{"status": "pending"}); err != nil {
		t.Fatalf("echoing pending: %v", err)
	}
	for _, status := range []string{"approved", "paid", "voided", "draft"} {
		if err := entitypolicy.PrepareGenericUpdate("CommissionEntry", pending, map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a direct update to %s to fail", status)
		}
	}
}
