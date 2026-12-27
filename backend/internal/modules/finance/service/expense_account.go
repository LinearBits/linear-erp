package service

import (
	"context"
	"log/slog"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// expenseCategorySubtypes books an expense category on its own line of the
// profit and loss: rent on Rent Expense, supplies on Office Supplies… A
// category without one (or a chart without such an account) books on the
// general expenses posting account.
var expenseCategorySubtypes = map[string]string{
	"rent":      "rent_expense",
	"utilities": "utilities_expense",
	"marketing": "marketing_expense",
	"supplies":  "operating_expense",
	"wages":     "payroll_expense",
}

// expenseDebitLine is the debit side of an expense journal for its category:
// the account the company chose for the category (Settings → Finance →
// Expense categories) when it is an active expense account of the company,
// else the category's automatic account.
func (s *DefaultService) expenseDebitLine(ctx context.Context, tenantID, companyID string, expense map[string]any, amount float64, note string) types.TransactionLedger {
	line := types.TransactionLedger{AccountType: expenseAccountSymbol, Debit: amount, Notes: note}
	if id := s.expenseCategoryAccount(ctx, tenantID, companyID, crud.Stringify(expense["category"])); id != "" {
		line.AccountType = ""
		line.AccountID = id
	}
	return line
}

// expenseCategoryAccount is the account an expense category is booked to: the
// one the company chose for it, else the category's automatic account; "" when
// it has neither and is a general expense.
func (s *DefaultService) expenseCategoryAccount(ctx context.Context, tenantID, companyID, category string) string {
	category = strings.ToLower(strings.TrimSpace(category))
	if id := s.chosenExpenseAccount(ctx, tenantID, companyID, category); id != "" {
		return id
	}
	if subtype := expenseCategorySubtypes[category]; subtype != "" {
		return s.firstActiveAccountOfSubtype(ctx, tenantID, companyID, subtype)
	}
	return ""
}

// firstActiveAccountOfSubtype is the company's active account of the subtype
// with the lowest code, or "" when the chart has none.
func (s *DefaultService) firstActiveAccountOfSubtype(ctx context.Context, tenantID, companyID, subtype string) string {
	rows, _, err := s.Repo().List(ctx, "Account", map[string]any{
		"tenant_id":       tenantID,
		"company_id":      companyID,
		"account_subtype": subtype,
		"__skip_total":    true,
	}, 50, 0)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "finance.expense_account.list_subtype_failed",
			logging.ErrorAttr(err),
			slog.String("account_subtype", subtype),
		)
		return ""
	}
	active := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if accountActive(row) && !crud.ToBool(row["archived"]) {
			active = append(active, row)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		return crud.Stringify(active[i]["account_code"]) < crud.Stringify(active[j]["account_code"])
	})
	if len(active) == 0 {
		return ""
	}
	return crud.Stringify(active[0]["id"])
}

// chosenExpenseAccount is the company's chosen account for the category, ""
// when none is chosen or it is not an active expense account of the company.
func (s *DefaultService) chosenExpenseAccount(ctx context.Context, tenantID, companyID, category string) string {
	if category == "" {
		return ""
	}
	_, settings, err := s.companyFinanceSettings(ctx, companyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "finance.expense_account.settings_failed",
			logging.ErrorAttr(err), slog.String("category", category))
		return ""
	}
	id := financesettings.ExpenseCategoryAccount(settings, category)
	if id == "" {
		return ""
	}
	account, err := s.Repo().Get(ctx, "Account", id)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "finance.expense_account.get_chosen_failed",
				logging.ErrorAttr(err),
				slog.String("category", category),
				slog.String("account_id", id),
			)
		}
		return ""
	}
	if account == nil || !rowInScope(account, tenantID, companyID) || !accountActive(account) ||
		crud.ToBool(account["archived"]) || strings.ToLower(crud.Stringify(account["account_type"])) != "expense" {
		return ""
	}
	return crud.Stringify(account["id"])
}
