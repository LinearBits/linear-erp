package inventory

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotUncompleteStockCount(t *testing.T) {
	if err := entitypolicy.PrepareGenericUpdate("StockCount", map[string]any{"status": "completed"}, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("keeping a count completed: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("StockCount", map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected a generic create as draft to fail: a count is recorded complete")
	}
	if err := entitypolicy.PrepareGenericUpdate("StockCount", map[string]any{"status": "completed"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning a completed count to draft to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("StockCount", map[string]any{"status": "draft"}, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("StockCount", map[string]any{"status": "completed"}, map[string]any{"status": "approved"}); err == nil {
		t.Fatal("expected approving by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("StockCount", map[string]any{"status": "approved"}); err == nil {
		t.Fatal("expected a generic create as approved to fail")
	}
}
