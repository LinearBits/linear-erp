package service

import (
	"context"
	"sort"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recoverLoans lowers what is owed by the instalments an approved run took.
// recovered is what the run's payslips say they took: the accrual journal
// credits exactly that to employee advances.
func (p *payrollRunPort) recoverLoans(ctx context.Context, companyID, runID string, booked time.Time, recovered float64, decimals int) error {
	if money.ToMinor(recovered, decimals) == 0 {
		return nil
	}
	items, err := allRows(ctx, p.crud.List, types.EntityPayrollPayItem, map[string]any{
		"company_id": companyID, "paid_in_run_id": runID, "source_type": types.PayItemSourceLoan,
	})
	if err != nil {
		return err
	}
	if money.ToMinor(sumItems(items, decimals), decimals) != money.ToMinor(recovered, decimals) {
		return apperr.Conflict("the loan instalments of this run changed since it was calculated; cancel it and run payroll again")
	}
	follows := rulehooks.Settled(ctx)
	return p.eachLoan(ctx, companyID, items, func(loan, item map[string]any) error {
		_, _, err := p.moveLoan(follows, loan, loanEntry{
			kind: types.LoanEntryPayroll, amount: -money.Round(conv.ToFloat64(item["amount"]), decimals), date: booked,
			runID: runID, itemID: conv.FirstString(item, "id"),
		}, types.LoanSettled, nil, decimals)
		return err
	})
}

// restoreLoans raises what is owed again by what a reversed run took. The
// instalments go back to waiting with the run's other pay items.
func (p *payrollRunPort) restoreLoans(ctx context.Context, companyID, runID string, date time.Time, recovered float64, reason string, decimals int) error {
	if money.ToMinor(recovered, decimals) == 0 {
		return nil
	}
	taken, err := allRows(ctx, p.crud.List, types.EntityEmployeeLoanEntry, map[string]any{
		"company_id": companyID, "payroll_run_id": runID, "entry_type": types.LoanEntryPayroll,
	})
	if err != nil {
		return err
	}
	if back := -sumItems(taken, decimals); money.ToMinor(back, decimals) != money.ToMinor(recovered, decimals) {
		return apperr.Conflict("the loan instalments of this run do not match its payslips")
	}
	for _, entry := range taken {
		entry["source_id"] = entry["loan_id"]
	}
	follows := rulehooks.Settled(ctx)
	return p.eachLoan(ctx, companyID, taken, func(loan, entry map[string]any) error {
		_, _, err := p.moveLoan(follows, loan, loanEntry{
			kind: types.LoanEntryReversal, amount: -money.Round(conv.ToFloat64(entry["amount"]), decimals), date: date, reason: reason,
			runID: runID, itemID: conv.FirstString(entry, "pay_item_id"), reversesID: conv.FirstString(entry, "id"),
		}, types.LoanSettled, nil, decimals)
		return err
	})
}

// eachLoan locks the loan of each row (source_id) and calls fn, one loan
// after the other in the order of their ids.
func (p *payrollRunPort) eachLoan(ctx context.Context, companyID string, rows []map[string]any, fn func(loan, row map[string]any) error) error {
	sort.SliceStable(rows, func(i, j int) bool {
		return conv.FirstString(rows[i], "source_id") < conv.FirstString(rows[j], "source_id")
	})
	scope := tenant.FromContext(ctx)
	scope.CompanyID = companyID
	var loan map[string]any
	for _, row := range rows {
		if id := conv.FirstString(row, "source_id"); loan == nil || conv.FirstString(loan, "id") != id {
			locked, err := p.lockLoan(ctx, scope, id)
			if err != nil {
				return err
			}
			loan = locked
		}
		if err := fn(loan, row); err != nil {
			return err
		}
	}
	return nil
}
