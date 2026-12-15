package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// A category with its own chart line books there (rent on Rent Expense);
// one without (or a chart lacking the account) books on general expenses.
func TestRecordPaidExpenseBooksCategoryAccount(t *testing.T) {
	svc, finance, mock, ctx := pettyCashService(t, &fakeDrawer{})
	mock.Seed("Account", map[string]any{"id": "acc-rent", "tenant_id": "t1", "company_id": "c1", "account_code": "6100", "account_subtype": "rent_expense", "account_type": "expense", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "acc-rent-old", "tenant_id": "t1", "company_id": "c1", "account_code": "6050", "account_subtype": "rent_expense", "account_type": "expense", "is_active": false})

	if _, err := svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{Amount: 10, Description: "Shop rent", Category: "Rent", IdempotencyKey: "r-1"}); err != nil {
		t.Fatal(err)
	}
	if lines := string(finance.journal.Entries); !strings.Contains(lines, `"account_id":"acc-rent"`) {
		t.Fatalf("rent journal lines = %s, want the Rent Expense account", lines)
	}

	if _, err := svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{Amount: 5, Description: "Taxi", Category: "Transport", IdempotencyKey: "r-2"}); err != nil {
		t.Fatal(err)
	}
	if lines := string(finance.journal.Entries); strings.Contains(lines, "acc-rent") {
		t.Fatalf("transport journal lines = %s, want general expenses", lines)
	}
}

// A category the company pointed at an account (Settings → Finance) books
// there; an archived, foreign or non-expense choice falls back to the
// automatic account.
func TestRecordPaidExpenseUsesChosenCategoryAccount(t *testing.T) {
	svc, finance, mock, ctx := pettyCashService(t, &fakeDrawer{})
	mock.Seed("Account", map[string]any{"id": "acc-fuel", "tenant_id": "t1", "company_id": "c1", "account_code": "6420", "account_type": "expense", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "acc-asset", "tenant_id": "t1", "company_id": "c1", "account_code": "1500", "account_type": "asset", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "acc-other-co", "tenant_id": "t1", "company_id": "c2", "account_code": "6430", "account_type": "expense", "is_active": true})
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "settings": map[string]any{
		"expense_category_accounts": map[string]any{"transport": "acc-fuel", "maintenance": "acc-asset", "other": "acc-other-co"},
	}})

	if _, err := svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{Amount: 5, Description: "Taxi", Category: "Transport", IdempotencyKey: "c-1"}); err != nil {
		t.Fatal(err)
	}
	if lines := string(finance.journal.Entries); !strings.Contains(lines, `"account_id":"acc-fuel"`) {
		t.Fatalf("transport lines = %s, want the chosen account", lines)
	}
	for i, cat := range []string{"Maintenance", "Other"} {
		if _, err := svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{Amount: 5, Description: cat, Category: cat, IdempotencyKey: "c-x" + string(rune('a'+i))}); err != nil {
			t.Fatal(err)
		}
		if lines := string(finance.journal.Entries); strings.Contains(lines, "acc-asset") || strings.Contains(lines, "acc-other-co") {
			t.Fatalf("%s lines = %s, want general expenses", cat, lines)
		}
	}
}
