package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The instalments of an active loan are approved pay items. What they and the
// ones on payslips of runs nobody approved yet add up to is always what is
// owed on the loan.

func loanItemName(kind string) string {
	if kind == types.LoanKindLoan {
		return "Loan repayment"
	}
	return "Salary advance repayment"
}

// loanItems locks a loan's instalments no run has taken, the last one first.
func (p *payrollRunPort) loanItems(ctx context.Context, loan map[string]any) ([]map[string]any, error) {
	rows, err := allRows(ctx, p.crud.ListForUpdate, types.EntityPayrollPayItem, map[string]any{
		"company_id": conv.FirstString(loan, "company_id"), "source_type": types.PayItemSourceLoan,
		"source_id": conv.FirstString(loan, "id"), "status": types.PayItemApproved,
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := payrollDate(rows[i], "effective_date"), payrollDate(rows[j], "effective_date")
		if a != b {
			return a > b
		}
		return conv.ToFloat64(rows[i]["source_line"]) > conv.ToFloat64(rows[j]["source_line"])
	})
	return rows, nil
}

func sumItems(items []map[string]any, decimals int) float64 {
	total := 0.0
	for _, item := range items {
		total += conv.ToFloat64(item["amount"])
	}
	return money.Round(total, decimals)
}

// addInstallments plans amount from first, after the loan's earlier lines.
func (p *payrollRunPort) addInstallments(ctx context.Context, loan map[string]any, amount, instalment float64, first time.Time, decimals int) error {
	loanID := conv.FirstString(loan, "id")
	earlier, err := allRows(ctx, p.crud.List, types.EntityPayrollPayItem, map[string]any{
		"company_id": conv.FirstString(loan, "company_id"), "source_type": types.PayItemSourceLoan, "source_id": loanID,
	})
	if err != nil {
		return err
	}
	line := 0
	for _, row := range earlier {
		line = max(line, int(conv.ToFloat64(row["source_line"])))
	}
	scope := tenant.FromContext(ctx)
	for i, inst := range planInstallments(amount, instalment, first, decimals) {
		if _, err := p.crud.Create(ctx, types.EntityPayrollPayItem, map[string]any{
			"id": uuid.NewString(), "tenant_id": scope.TenantID, "company_id": conv.FirstString(loan, "company_id"),
			"employee_id": conv.FirstString(loan, "employee_id"), "name": loanItemName(conv.FirstString(loan, "kind")),
			"kind": types.PayItemDeduction, "amount": inst.amount, "is_taxable": false, "books_to": types.PayItemBooksToAdvance,
			"effective_date": inst.due.Format(time.DateOnly), "status": types.PayItemApproved,
			"approved_by": conv.FirstString(loan, "approved_by"), "approved_at": time.Now().UTC(),
			"source_type": types.PayItemSourceLoan, "source_id": loanID, "source_line": line + i + 1,
			"created_by_id": scope.UserID,
		}); err != nil {
			return fmt.Errorf("plan loan instalment: %w", err)
		}
	}
	return nil
}

// dropInstallments takes amount off the end of the plan. What an unapproved
// run already put on a payslip cannot be taken back here.
func (p *payrollRunPort) dropInstallments(ctx context.Context, loan map[string]any, amount float64, why string, decimals int) error {
	items, err := p.loanItems(ctx, loan)
	if err != nil {
		return err
	}
	if planned := sumItems(items, decimals); money.ToMinor(amount, decimals) > money.ToMinor(planned, decimals) {
		return apperr.Conflict(fmt.Sprintf(
			"a payroll run that is not approved yet takes %.*f of this loan; approve or cancel that run first",
			decimals, money.Round(conv.ToFloat64(loan["outstanding"])-planned, decimals)))
	}
	left := money.ToMinor(amount, decimals)
	for _, item := range items {
		if left <= 0 {
			break
		}
		owed := money.ToMinor(conv.ToFloat64(item["amount"]), decimals)
		patch := map[string]any{"status": types.PayItemCancelled, "reason": why}
		if owed > left {
			patch = map[string]any{"amount": money.FromMinor(owed-left, decimals)}
		}
		left -= min(owed, left)
		id := conv.FirstString(item, "id")
		if _, err := p.crud.Update(ctx, types.EntityPayrollPayItem, id, patch); err != nil {
			return err
		}
		if patch["status"] != nil {
			if err := crud.PublishStatusChange(ctx, types.EntityPayrollPayItem, id, item, patch); err != nil {
				return err
			}
		}
	}
	return nil
}

// loanEntry is a movement of what is owed on a loan.
type loanEntry struct {
	id, kind                  string
	amount                    float64 // signed: what it adds to the balance
	date                      time.Time
	account, method           any
	reference, reason         any
	journalID                 any
	runID, itemID, reversesID any
}

// moveLoan records a movement and the balance it leaves: settled (or the
// status given in emptied) at zero, active above it.
func (p *payrollRunPort) moveLoan(ctx context.Context, loan map[string]any, e loanEntry, emptied string, extra map[string]any, decimals int) (float64, string, error) {
	scope := tenant.FromContext(ctx)
	loanID := conv.FirstString(loan, "id")
	left := money.Round(conv.ToFloat64(loan["outstanding"])+e.amount, decimals)
	if left < 0 || left > conv.ToFloat64(loan["principal"]) {
		return 0, "", apperr.Conflict("this would leave the loan with a balance it cannot have; refresh and try again")
	}
	if e.id == "" {
		e.id = uuid.NewString()
	}
	if _, err := p.crud.Create(ctx, types.EntityEmployeeLoanEntry, map[string]any{
		"id": e.id, "tenant_id": scope.TenantID, "company_id": conv.FirstString(loan, "company_id"), "loan_id": loanID,
		"entry_type": e.kind, "amount": e.amount, "entry_date": e.date.Format(time.DateOnly),
		"payment_account_id": e.account, "payment_method": e.method, "reference": e.reference, "reason": e.reason,
		"journal_id": e.journalID, "payroll_run_id": e.runID, "pay_item_id": e.itemID, "reverses_entry_id": e.reversesID,
		"created_by_id": scope.UserID,
	}); err != nil {
		return 0, "", err
	}
	status := types.LoanActive
	if left == 0 {
		status = emptied
	}
	patch := map[string]any{"outstanding": left, "status": status}
	for k, v := range extra {
		patch[k] = v
	}
	if _, err := p.crud.Update(ctx, types.EntityEmployeeLoan, loanID, patch); err != nil {
		return 0, "", err
	}
	before := conv.FirstString(loan, "status")
	if before != status {
		if err := crud.PublishStatusChange(ctx, types.EntityEmployeeLoan, loanID, loan, patch); err != nil {
			return 0, "", err
		}
	}
	loan["outstanding"], loan["status"] = left, status
	return left, status, nil
}
