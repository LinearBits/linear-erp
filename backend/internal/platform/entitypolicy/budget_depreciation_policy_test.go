package entitypolicy

import "testing"

func TestBudgetLineAndDepreciationEntryAreFixedOnceApproved(t *testing.T) {
	if err := CheckProtectedFieldChange("BudgetLine", map[string]any{"status": "locked", "amount": 100.0}, map[string]any{"amount": 500.0}); err == nil {
		t.Fatal("a locked budget line amount must not change")
	}
	if err := CheckProtectedFieldChange("BudgetLine", map[string]any{"status": "approved", "amount": 100.0}, map[string]any{"amount": 500.0}); err == nil {
		t.Fatal("an approved budget line amount must not change")
	}
	if err := CheckProtectedFieldChange("BudgetLine", map[string]any{"status": "draft", "amount": 100.0}, map[string]any{"amount": 500.0}); err != nil {
		t.Fatalf("a draft budget line stays editable: %v", err)
	}
	if err := CheckGenericStatusChange("BudgetLine", map[string]any{"status": "locked"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("a locked budget line must not return to draft")
	}
	if err := CheckProtectedFieldChange("DepreciationSchedule", map[string]any{"status": "active", "useful_life_months": 12}, map[string]any{"useful_life_months": 24}); err == nil {
		t.Fatal("an active schedule's useful life must not change")
	}
	if err := CheckProtectedFieldChange("DepreciationSchedule", map[string]any{"status": "draft", "useful_life_months": 12}, map[string]any{"useful_life_months": 24}); err != nil {
		t.Fatalf("a draft schedule stays editable: %v", err)
	}
	if err := CheckGenericStatusChange("DepreciationSchedule", map[string]any{"status": "draft"}, map[string]any{"status": "active"}); err == nil {
		t.Fatal("a schedule is activated only by activateDepreciationSchedule")
	}
	if err := CheckGenericStatusChange("DepreciationSchedule", map[string]any{"status": "active"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("an active schedule must not return to draft")
	}
}
