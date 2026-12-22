package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ProcessExpenseAccounting accrues an approved expense (Dr Expense / Cr
// employee payable), once per expense. Paying it out is reimburseExpense,
// which settles the payable this journal credited.
func (s *DefaultService) ProcessExpenseAccounting(
	ctx context.Context,
	req types.ProcessExpenseAccountingRequest,
) (*types.ProcessExpenseAccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProcessExpenseAccounting")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ProcessExpenseAccounting")

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	expense, err := s.fetchJournalSourceEntity(ctx, "Expense", resolved.TenantID, resolved.CompanyID, req.ExpenseID)
	if err != nil {
		return nil, err
	}
	status := strings.ToLower(strings.TrimSpace(crud.Stringify(expense["status"])))
	if status != "approved" {
		return nil, apperr.Validation(fmt.Sprintf("expense status %q cannot be accrued; only an approved expense is", status))
	}
	amount := expenseAmount(expense)
	if amount <= 0 {
		return nil, apperr.Validation("expense amount must be positive")
	}
	refNum := expenseReference(expense)
	// An expense approved after its month was closed is accrued in the open
	// period it was approved in: the closed month keeps its balances, and the
	// approval does not fail on a date nobody can post to.
	date, err := s.reversalPostingDate(ctx, resolved.TenantID, resolved.CompanyID, s.expenseAccountingDay(ctx, resolved.CompanyID, expense))
	if err != nil {
		return nil, err
	}

	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	res, err := s.postDocumentJournalAs(ctx, resolved.TenantID, resolved.CompanyID, "expense", req.ExpenseID, "Expense", expenseDocumentNumber(expense), refNum, date,
		append(s.expenseDebitLines(ctx, resolved.TenantID, resolved.CompanyID, expense, decimals, "Expense "+refNum),
			types.TransactionLedger{AccountType: expensePayableSymbol, Credit: amount, Notes: "Payable for expense " + refNum}))
	if err != nil {
		return nil, err
	}
	return &types.ProcessExpenseAccountingResponse{
		Success:   true,
		JournalID: res.JournalID,
	}, nil
}
