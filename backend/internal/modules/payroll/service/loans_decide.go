package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func loanScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" || strings.TrimSpace(scope.UserID) == "" {
		return scope, apperr.Forbidden("staff loans need a signed-in user in a company")
	}
	return scope, nil
}

// lockLoan locks a loan of the company. Every step on a loan starts here;
// its instalments are locked after it.
func (p *payrollRunPort) lockLoan(ctx context.Context, scope tenant.Scope, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("say which loan")
	}
	rows, _, err := p.crud.ListForUpdate(ctx, types.EntityEmployeeLoan, map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound(types.EntityEmployeeLoan, id)
	}
	return rows[0], nil
}

// loanStep runs one step on a locked loan in a transaction, and records it.
func (p *payrollRunPort) loanStep(ctx context.Context, id, action string, details map[string]any, step func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error)) (types.LoanResult, error) {
	scope, err := loanScope(ctx)
	if err != nil {
		return types.LoanResult{}, err
	}
	var out types.LoanResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		loan, err := p.lockLoan(txCtx, scope, id)
		if err != nil {
			return err
		}
		decimals, err := plugincaps.CompanyDecimals(txCtx, p.crud, scope.CompanyID)
		if err != nil {
			return err
		}
		out, err = step(txCtx, scope, loan, decimals)
		return err
	})
	if err != nil {
		return types.LoanResult{}, err
	}
	if !out.AlreadyDone {
		p.audit.Write(ctx, types.EntityEmployeeLoan, out.ID, action, details)
	}
	return out, nil
}

func loanResult(loan map[string]any) types.LoanResult {
	return types.LoanResult{ID: conv.FirstString(loan, "id"), Status: conv.FirstString(loan, "status"), Outstanding: conv.ToFloat64(loan["outstanding"])}
}

func alreadyDone(loan map[string]any) types.LoanResult {
	out := loanResult(loan)
	out.AlreadyDone = true
	return out
}

func requireReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", apperr.Validation("say why")
	}
	if utf8.RuneCountInString(reason) > maxLoanText {
		return "", apperr.Validation("the reason is too long")
	}
	return reason, nil
}

// notForSelf refuses a decision on the caller's own loan, unless nobody else
// in the company may approve payroll.
func (p *payrollRunPort) notForSelf(ctx context.Context, scope tenant.Scope, loan map[string]any) error {
	return p.notOwnPay(ctx, scope, conv.FirstString(loan, "employee_id"), "this money is for you; someone else must decide")
}

// notOwnPay refuses, with refusal, what the caller records about their own
// money as an employee, with the same exception.
func (p *payrollRunPort) notOwnPay(ctx context.Context, scope tenant.Scope, employeeID, refusal string) error {
	own, err := p.ownEmployeeIDs(ctx, scope.CompanyID, scope.UserID)
	if err != nil || !own[employeeID] {
		return err
	}
	return p.soleApprover(ctx, refusal)
}

// setLoanStatus moves a loan that owes nothing.
func (p *payrollRunPort) setLoanStatus(ctx context.Context, loan map[string]any, status string, extra map[string]any) (types.LoanResult, error) {
	id := conv.FirstString(loan, "id")
	patch := map[string]any{"status": status}
	for k, v := range extra {
		patch[k] = v
	}
	if _, err := p.crud.Update(ctx, types.EntityEmployeeLoan, id, patch); err != nil {
		return types.LoanResult{}, err
	}
	if err := crud.PublishStatusChange(ctx, types.EntityEmployeeLoan, id, loan, patch); err != nil {
		return types.LoanResult{}, err
	}
	return types.LoanResult{ID: id, Status: status}, nil
}

// ApproveLoan agrees to a requested loan. No money moves yet.
func (p *payrollRunPort) ApproveLoan(ctx context.Context, req types.LoanRequest) (types.LoanResult, error) {
	return p.loanStep(ctx, req.ID, "approve", nil, func(ctx context.Context, scope tenant.Scope, loan map[string]any, _ int) (types.LoanResult, error) {
		switch conv.FirstString(loan, "status") {
		case types.LoanRequested:
		case types.LoanApproved, types.LoanActive, types.LoanSettled:
			return alreadyDone(loan), nil
		default:
			return types.LoanResult{}, apperr.Conflict("this loan was " + conv.FirstString(loan, "status") + "; write a new one")
		}
		if err := p.notForSelf(ctx, scope, loan); err != nil {
			return types.LoanResult{}, err
		}
		if scope.UserID == conv.FirstString(loan, "created_by_id") || scope.UserID == conv.FirstString(loan, "updated_by_id") {
			if err := p.soleApprover(ctx, "a loan must be approved by someone other than the person who wrote it"); err != nil {
				return types.LoanResult{}, err
			}
		}
		return p.setLoanStatus(ctx, loan, types.LoanApproved, map[string]any{"approved_by": scope.UserID, "approved_at": time.Now().UTC()})
	})
}

// RejectLoan turns a requested loan down. The employee reads the reason.
func (p *payrollRunPort) RejectLoan(ctx context.Context, req types.LoanRequest) (types.LoanResult, error) {
	reason, err := requireReason(req.Reason)
	if err != nil {
		return types.LoanResult{}, err
	}
	return p.loanStep(ctx, req.ID, "reject", map[string]any{"reason": reason}, func(ctx context.Context, _ tenant.Scope, loan map[string]any, _ int) (types.LoanResult, error) {
		switch conv.FirstString(loan, "status") {
		case types.LoanRequested:
			return p.setLoanStatus(ctx, loan, types.LoanRejected, map[string]any{"decision_note": reason})
		case types.LoanRejected:
			return alreadyDone(loan), nil
		}
		return types.LoanResult{}, apperr.Conflict("this loan was already decided")
	})
}

// CancelLoan withdraws a loan nothing was repaid of. One already paid out has
// its payment posted the other way: the money came straight back.
func (p *payrollRunPort) CancelLoan(ctx context.Context, req types.LoanRequest) (types.LoanResult, error) {
	reason, err := requireReason(req.Reason)
	if err != nil {
		return types.LoanResult{}, err
	}
	return p.loanStep(ctx, req.ID, "cancel", map[string]any{"reason": reason}, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		switch conv.FirstString(loan, "status") {
		case types.LoanRequested, types.LoanApproved:
			return p.setLoanStatus(ctx, loan, types.LoanCancelled, map[string]any{"decision_note": reason})
		case types.LoanCancelled:
			return alreadyDone(loan), nil
		case types.LoanActive:
		default:
			return types.LoanResult{}, apperr.Conflict("this loan is closed and cannot be cancelled")
		}
		principal := conv.ToFloat64(loan["principal"])
		if money.ToMinor(conv.ToFloat64(loan["outstanding"]), decimals) != money.ToMinor(principal, decimals) {
			return types.LoanResult{}, apperr.Conflict("part of this loan was repaid; record the rest as a repayment or write it off")
		}
		if err := p.notForSelf(ctx, scope, loan); err != nil {
			return types.LoanResult{}, err
		}
		if err := p.dropInstallments(ctx, loan, principal, "Loan cancelled: "+reason, decimals); err != nil {
			return types.LoanResult{}, err
		}
		entries, err := p.loanEntries(ctx, loan)
		if err != nil {
			return types.LoanResult{}, err
		}
		var paidOut map[string]any
		for _, entry := range entries {
			if conv.FirstString(entry, "entry_type") == types.LoanEntryPaidOut {
				paidOut = entry
			}
		}
		if paidOut == nil {
			return types.LoanResult{}, apperr.Conflict("the payment of this loan was not found")
		}
		return p.undoLoanEntry(ctx, scope, loan, paidOut, reason, types.LoanCancelled, map[string]any{"decision_note": reason}, decimals)
	})
}

// RescheduleLoan replaces the instalments payroll has not taken yet.
func (p *payrollRunPort) RescheduleLoan(ctx context.Context, req types.RescheduleLoanRequest) (types.LoanResult, error) {
	first, err := time.Parse(time.DateOnly, strings.TrimSpace(req.NextDeductionDate))
	if err != nil {
		return types.LoanResult{}, apperr.Validation("next_deduction_date must be a YYYY-MM-DD date")
	}
	details := map[string]any{"installment_amount": req.InstallmentAmount, "next_deduction_date": first.Format(time.DateOnly)}
	return p.loanStep(ctx, req.ID, "reschedule", details, func(ctx context.Context, scope tenant.Scope, loan map[string]any, decimals int) (types.LoanResult, error) {
		if conv.FirstString(loan, "status") != types.LoanActive {
			return types.LoanResult{}, apperr.Conflict("only a loan that is being repaid can change its instalments")
		}
		if first.Before(companyday.Today(ctx, p.crud, scope.CompanyID, time.Now()).AddDate(0, -1, 0)) {
			return types.LoanResult{}, apperr.Validation("the next deduction cannot be more than a month ago")
		}
		if err := p.notForSelf(ctx, scope, loan); err != nil {
			return types.LoanResult{}, err
		}
		items, err := p.loanItems(ctx, loan)
		if err != nil {
			return types.LoanResult{}, err
		}
		planned := sumItems(items, decimals)
		if planned <= 0 {
			return types.LoanResult{}, apperr.Conflict("a payroll run that is not approved yet takes the rest of this loan; approve or cancel that run first")
		}
		instalment, err := loanAmount(req.InstallmentAmount, decimals, "the amount taken each month")
		if err != nil {
			return types.LoanResult{}, err
		}
		if err := checkInstallmentCount(planned, instalment); err != nil {
			return types.LoanResult{}, err
		}
		if err := p.dropInstallments(ctx, loan, planned, "Instalments changed", decimals); err != nil {
			return types.LoanResult{}, err
		}
		if err := p.addInstallments(ctx, loan, planned, instalment, first, decimals); err != nil {
			return types.LoanResult{}, err
		}
		principal := conv.ToFloat64(loan["principal"])
		if _, err := p.crud.Update(ctx, types.EntityEmployeeLoan, conv.FirstString(loan, "id"), map[string]any{"installment_amount": min(instalment, principal)}); err != nil {
			return types.LoanResult{}, err
		}
		return loanResult(loan), nil
	})
}
