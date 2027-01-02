package budgeting_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsBudgetLinesDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("BudgetLine", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft line: %v", err)
	}
	for _, status := range []string{"approved", "locked"} {
		if err := entitypolicy.PrepareGenericCreate("BudgetLine", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	draft := map[string]any{"status": "draft"}
	if err := entitypolicy.PrepareGenericUpdate("BudgetLine", draft, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("echoing draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("BudgetLine", draft, map[string]any{"status": "approved"}); err == nil {
		t.Fatal("expected approving by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("BudgetLine", map[string]any{"status": "approved"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning an approved line to draft to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("BudgetLine", map[string]any{"status": "approved"}, map[string]any{"status": "locked"}); err == nil {
		t.Fatal("expected locking by a direct update to fail")
	}
}

func TestCheckGenericArchive_Budget(t *testing.T) {
	for _, st := range []string{"draft", "closed"} {
		if err := entitypolicy.CheckGenericArchive("Budget", map[string]any{"status": st}); err != nil {
			t.Fatalf("archiving %s budget failed: %v", st, err)
		}
	}
	for _, st := range []string{"pending", "approved"} {
		if err := entitypolicy.CheckGenericArchive("Budget", map[string]any{"status": st}); err == nil {
			t.Fatalf("budget in status %s must not archive before close", st)
		}
	}
}
