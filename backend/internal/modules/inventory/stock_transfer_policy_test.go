package inventory

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsStockTransfersDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("StockTransfer", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	for _, status := range []string{"pending", "in_transit", "received", "cancelled"} {
		if err := entitypolicy.PrepareGenericCreate("StockTransfer", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	draft := map[string]any{"status": "draft"}
	if err := entitypolicy.PrepareGenericUpdate("StockTransfer", draft, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("StockTransfer", map[string]any{"status": "in_transit"}, map[string]any{"status": "received"}); err == nil {
		t.Fatal("expected receiving by a direct update to fail")
	}
}
