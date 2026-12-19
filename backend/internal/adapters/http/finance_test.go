package http

import (
	"net/http"
	"testing"
)

func TestFinance_ExpenseCreateAndList(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	createResp := doEntityPost(t, handler, "/Expense/", map[string]any{
		"id":       "exp-1",
		"name":     "Office Supplies",
		"amount":   125.50,
		"category": "office",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", createResp.Code, createResp.Body.String())
	}

	listResp := doEntityPost(t, handler, "/Expense/list", nil)
	if listResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for list, got %d body=%s", listResp.Code, listResp.Body.String())
	}
}

func TestFinance_JournalEntryCreate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/JournalEntry/", map[string]any{
		"id":             "je-1",
		"name":           "Adjusting Entry",
		"journal_number": "JE-001",
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func TestFinance_BudgetLifecycle(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	createResp := doEntityPost(t, handler, "/Budget/", map[string]any{
		"id":          "budget-1",
		"name":        "FY 2026",
		"fiscal_year": "2026",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", createResp.Code, createResp.Body.String())
	}

	updateResp := doEntityPatch(t, handler, "/Budget/budget-1", map[string]any{
		"name": "Q1 Budget Revised",
	})
	if updateResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for update, got %d body=%s", updateResp.Code, updateResp.Body.String())
	}

	getResp := doEntityGet(t, handler, "/Budget/budget-1")
	if getResp.Code != http.StatusOK {
		t.Fatalf("expected 200 for get, got %d body=%s", getResp.Code, getResp.Body.String())
	}

	// Approval is the approveBudget action (budget:approve), not an edit.
	approveResp := doEntityPatch(t, handler, "/Budget/budget-1", map[string]any{"status": "approved"})
	if approveResp.Code == http.StatusOK {
		t.Fatalf("a generic update approved the budget: body=%s", approveResp.Body.String())
	}
}

func TestFinance_FixedAssetCreate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	invalid := doEntityPost(t, handler, "/FixedAsset/", map[string]any{
		"id":   "fa-bad",
		"name": "Missing Code and Category",
	})
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when asset_code/category omitted, got %d body=%s", invalid.Code, invalid.Body.String())
	}

	resp := doEntityPost(t, handler, "/FixedAsset/", map[string]any{
		"id":         "fa-1",
		"asset_code": "FA-001",
		"name":       "Company Vehicle",
		"category":   "vehicles",
	})
	if resp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create, got %d body=%s", resp.Code, resp.Body.String())
	}
}
