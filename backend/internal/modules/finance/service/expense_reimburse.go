package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// defaultExpensePaymentAccount is the posting symbol an expense is paid from
// when the caller names no account: the company's bank account, added from
// the standard chart when the company has none.
const defaultExpensePaymentAccount = "bank"

// expensePaymentAccountSubtypes are the chart subtypes money is paid out of.
var expensePaymentAccountSubtypes = map[string]bool{"cash": true, "bank": true}

// ExpenseReimbursementKey is the dedupe key of an expense's payment journal.
func ExpenseReimbursementKey(expenseID string) string {
	return "expense-reimbursement:" + expenseID
}

// ReimburseExpense pays out an approved expense: in one transaction, with the
// expense row locked, it posts Dr the payable the approval accrual credited /
// Cr the cash or bank account paid from, and marks the expense paid. Paying
// an already paid expense again posts nothing.
func (s *DefaultService) ReimburseExpense(ctx context.Context, req types.ReimburseExpenseRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReimburseExpense")
	defer span.End()
	ctx = logging.WithOperation(ctx, "finance", "ReimburseExpense")

	expenseID := strings.TrimSpace(req.ExpenseID)
	if expenseID == "" {
		return nil, apperr.Validation("expense_id is required")
	}
	paymentDate := time.Now().UTC()
	if raw := strings.TrimSpace(req.PaymentDate); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, apperr.Validation("payment_date must be a YYYY-MM-DD date")
		}
		paymentDate = d
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	expense, err := loadScopedExpense(ctx, s.Repo(), expenseID, resolved)
	if err != nil {
		return nil, err
	}
	if err := entityplugin.RejectSelfApproval(ctx, expenseOwner(expense), "expense"); err != nil {
		if apperr.IsForbidden(err) {
			return nil, apperr.Forbidden("you cannot reimburse your own expense")
		}
		return nil, err
	}
	poster, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.FinancePostCapability)
	if err != nil {
		return nil, apperr.ServiceUnavailable("finance posting is unavailable")
	}

	var out map[string]any
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, _, err := s.Repo().ListForUpdate(txCtx, "Expense", map[string]any{
			"id": expenseID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock expense: %w", err)
		}
		if len(rows) == 0 {
			return apperr.NotFoundMsg("expense not found")
		}
		locked := rows[0]
		switch strings.ToLower(strings.TrimSpace(crud.Stringify(locked["status"]))) {
		case "approved":
		case "paid":
			out = map[string]any{"expense": locked, "status": "paid", "already_paid": true}
			return nil
		default:
			return apperr.Validation("only an approved expense can be reimbursed")
		}

		payable, amount, err := s.expenseAccrualPayable(txCtx, resolved.TenantID, resolved.CompanyID, expenseID)
		if err != nil {
			return err
		}
		paymentAccount := defaultExpensePaymentAccount
		if ref := strings.TrimSpace(req.PaymentAccountID); ref != "" {
			if paymentAccount, err = s.expensePaymentAccount(txCtx, resolved.TenantID, resolved.CompanyID, ref); err != nil {
				return err
			}
		}
		refNum := expenseReference(locked)
		posted, err := poster.PostJournalEntry(txCtx, plugincaps.JournalEntryRequest{
			CompanyID:   resolved.CompanyID,
			Date:        paymentDate,
			Description: "Reimbursement of expense " + refNum,
			DedupeKey:   ExpenseReimbursementKey(expenseID),
			Lines: []plugincaps.JournalLine{
				{AccountID: payable, Debit: amount, Description: "Payable settled for expense " + refNum},
				{AccountID: paymentAccount, Credit: amount, Description: "Paid for expense " + refNum},
			},
			ReferenceType:   "expense",
			ReferenceID:     expenseID,
			ReferenceNumber: expenseDocumentNumber(locked),
			JournalType:     "expense_payment",
		})
		if err != nil {
			return fmt.Errorf("post expense reimbursement: %w", err)
		}
		if !posted.Posted || posted.EntryID == "" {
			return apperr.Validation("expense reimbursement journal was not posted: " + strings.Join(posted.ValidationErrors, "; "))
		}
		updated, err := s.Repo().Update(txCtx, "Expense", expenseID, map[string]any{
			"status": "paid", "paid_at": paymentDate, "reimbursed_by_id": tenant.FromContext(ctx).UserID,
		})
		if err != nil {
			return fmt.Errorf("mark expense paid: %w", err)
		}
		out = map[string]any{"expense": updated, "status": "paid", "journal_id": posted.EntryID, "amount": amount}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	return out, nil
}

// expenseAccrualPayable returns the account the expense's approval accrual
// credited and the amount credited: what the reimbursement settles.
func (s *DefaultService) expenseAccrualPayable(ctx context.Context, tenantID, companyID, expenseID string) (string, float64, error) {
	accrual, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("expense", expenseID))
	if err != nil {
		return "", 0, fmt.Errorf("find expense accrual: %w", err)
	}
	if accrual == nil {
		return "", 0, apperr.Validation("the expense has no accrual journal; it cannot be reimbursed")
	}
	lines, err := s.Repo().ListData(ctx, "TransactionLedger", map[string]any{
		"journal_id": accrual.ID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 50, 0)
	if err != nil {
		return "", 0, fmt.Errorf("load expense accrual lines: %w", err)
	}
	credited := map[string]float64{}
	for _, line := range lines {
		if c := conv.ToFloat64(line["credit"]); c > 0 {
			credited[crud.Stringify(line["account_id"])] += c
		}
	}
	if len(credited) != 1 {
		return "", 0, apperr.Validation("the expense accrual journal does not credit exactly one payable account")
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return "", 0, err
	}
	var account string
	var amount float64
	for a, c := range credited {
		account, amount = a, money.Round(c, decimals)
	}
	if account == "" || amount <= 0 {
		return "", 0, apperr.Validation("the expense accrual journal has no payable to settle")
	}
	return account, amount, nil
}

// expensePaymentAccount resolves the caller's payment account (id or code) to
// an active cash or bank account of the company.
func (s *DefaultService) expensePaymentAccount(ctx context.Context, tenantID, companyID, ref string) (string, error) {
	account, err := s.cashOrBankAccount(ctx, tenantID, companyID, ref, "an expense is paid from a cash or bank account")
	if err != nil {
		return "", err
	}
	return crud.Stringify(account["id"]), nil
}

// cashOrBankAccount resolves an account reference (id or code) to an active
// cash or bank account of the company; wrongKind is the message for any
// other account.
func (s *DefaultService) cashOrBankAccount(ctx context.Context, tenantID, companyID, ref, wrongKind string) (map[string]any, error) {
	var account map[string]any
	row, err := s.Repo().Get(ctx, "Account", ref)
	switch {
	case err == nil:
		if row != nil && rowInScope(row, tenantID, companyID) {
			account = row
		}
	case !apperr.IsNotFound(err) && !apperr.IsBadRequest(err):
		return nil, err
	}
	if account == nil {
		rows, err := s.Repo().ListData(ctx, "Account", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "account_code": ref, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			account = rows[0]
		}
	}
	if account == nil {
		return nil, apperr.Validation(fmt.Sprintf("payment account %q is not in the chart of accounts", ref))
	}
	if v, ok := account["is_active"]; ok && v != nil && !conv.ToBool(v) {
		return nil, apperr.Validation(fmt.Sprintf("payment account %q is inactive", ref))
	}
	if !strings.EqualFold(crud.Stringify(account["account_type"]), "asset") ||
		!expensePaymentAccountSubtypes[strings.ToLower(strings.TrimSpace(crud.Stringify(account["account_subtype"])))] {
		return nil, apperr.Validation(wrongKind)
	}
	return account, nil
}
