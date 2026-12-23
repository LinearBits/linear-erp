package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ApprovePayrollRun approves a calculated run directly: it posts the accrual
// journal (Dr payroll expense / Cr tax, deductions and net pay payable),
// finalizes the payslips and marks the run approved, in one transaction. A
// run waiting for its approval request, or one an active approval chain
// covers, is decided in the Approvals inbox instead. The user who started the
// run cannot approve it, unless they are the owner or tenant admin and nobody
// else in the company may approve payroll.
func (p *payrollRunPort) ApprovePayrollRun(ctx context.Context, req payrolltypes.PayrollRunRequest) (payrolltypes.PayrollRunResult, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	var result payrolltypes.PayrollRunResult
	selfApproved := false
	err := p.inTx(ctx, func(txCtx context.Context) error {
		var err error
		result, selfApproved, err = p.approvePayrollRun(txCtx, req)
		return err
	})
	if err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	if selfApproved {
		p.auditSelfApproval(ctx, req.PayrollRunID)
	}
	return result, nil
}

func (p *payrollRunPort) approvePayrollRun(ctx context.Context, req payrolltypes.PayrollRunRequest) (payrolltypes.PayrollRunResult, bool, error) {
	crud := p.crud
	run, status, err := lockRun(ctx, crud, req.TenantID, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return payrolltypes.PayrollRunResult{}, false, err
	}
	if status != runCalculated {
		return payrolltypes.PayrollRunResult{}, false, apperr.Validation(fmt.Sprintf("payroll run status %q cannot be approved; only calculated runs can be approved", status))
	}
	if err := p.refuseWorkflowDecidedRun(ctx, run); err != nil {
		return payrolltypes.PayrollRunResult{}, false, err
	}
	approver := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if approver == "" {
		return payrolltypes.PayrollRunResult{}, false, apperr.Forbidden("payroll approval requires a signed-in user")
	}
	selfApproved := false
	if approver == strings.TrimSpace(conv.FirstString(run, "created_by_id")) {
		if err := p.soleApproverError(ctx); err != nil {
			return payrolltypes.PayrollRunResult{}, false, err
		}
		selfApproved = true
	}

	allSlips, err := runPayslips(ctx, crud, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return payrolltypes.PayrollRunResult{}, false, err
	}
	// Approving a run that pays yourself is approving your own pay.
	if paid, err := p.approverIsPaidOnRun(ctx, req.CompanyID, approver, allSlips); err != nil {
		return payrolltypes.PayrollRunResult{}, false, err
	} else if paid {
		if err := p.soleApproverError(ctx); err != nil {
			return payrolltypes.PayrollRunResult{}, false, apperr.Forbidden("you are paid on this payroll run; someone else must approve it")
		}
		selfApproved = true
	}
	result, err := p.finalizeApproval(ctx, req, run, allSlips, approver)
	return result, selfApproved, err
}

// finalizeApproval approves the locked, calculated run: the accrual journal,
// the liabilities, the finalized payslips and the run header, recorded as
// approved by approver (a user, or the approval rules).
func (p *payrollRunPort) finalizeApproval(ctx context.Context, req payrolltypes.PayrollRunRequest, run map[string]any, allSlips []map[string]any, approver string) (payrolltypes.PayrollRunResult, error) {
	crud := p.crud
	if err := checkStoredPayrollChronology(ctx, crud, req.TenantID, req.CompanyID, run, true); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	payslips := make([]map[string]any, 0, len(allSlips))
	decimals := runDecimals(run)
	totals := payrollAmounts{decimals: decimals}
	for _, slip := range allSlips {
		if !strings.EqualFold(strings.TrimSpace(conv.FirstString(slip, "status")), "draft") {
			continue
		}
		a, err := payslipAmounts(slip, decimals)
		if err != nil {
			return payrolltypes.PayrollRunResult{}, err
		}
		totals = totals.plus(a)
		payslips = append(payslips, slip)
	}
	totals = totals.rounded()
	if len(payslips) == 0 {
		return payrolltypes.PayrollRunResult{}, apperr.Validation("payroll run has no payslips to approve; cancel it instead")
	}

	costs, err := departmentCosts(ctx, crud, p.pool, req.TenantID, req.CompanyID, run, payslips, totals)
	if err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	journalEntryID := ""
	if lines := accrualLines(totals, costs); len(lines) > 0 {
		entry := plugincaps.JournalEntryRequest{
			CompanyID:       req.CompanyID,
			Description:     "Payroll run " + firstNonEmpty(conv.FirstString(run, "run_number"), req.PayrollRunID),
			DedupeKey:       "payroll-run:" + req.PayrollRunID,
			Lines:           lines,
			ReferenceType:   "payroll_run",
			ReferenceID:     req.PayrollRunID,
			ReferenceNumber: conv.FirstString(run, "run_number"),
			JournalType:     "payroll",
		}
		booked := bookingDate(run)
		if date, err := time.Parse(time.DateOnly, booked); err == nil {
			entry.Date = date
		}
		posted, err := p.postJournal(ctx, entry, "payroll journal")
		if err != nil {
			return payrolltypes.PayrollRunResult{}, explainClosedPeriod(err, booked)
		}
		journalEntryID = posted
	}

	bookedOn, err := time.Parse(time.DateOnly, bookingDate(run))
	if err != nil {
		bookedOn = time.Now().UTC()
	}
	if err := p.recoverLoans(ctx, req.CompanyID, req.PayrollRunID, bookedOn, totals.advanceRecovered, decimals); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	if err := accrueLiabilities(ctx, crud, req.TenantID, req.CompanyID, totals); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	for _, slip := range payslips {
		slipID := conv.FirstString(slip, "id")
		if _, err := crud.Update(ctx, "Payslip", slipID, map[string]any{"status": "finalized"}); err != nil {
			return payrolltypes.PayrollRunResult{}, err
		}
		ev := events.Event{
			Type:      events.PayslipFinalized,
			TenantID:  req.TenantID,
			CompanyID: req.CompanyID,
			EntityID:  slipID,
			Payload: map[string]any{
				"payroll_run_id":   req.PayrollRunID,
				"journal_entry_id": journalEntryID,
				"net_pay":          conv.ToFloat64(slip["net_pay"]),
			},
		}
		if err := p.outbox.Enqueue(ctx, ev); err != nil {
			return payrolltypes.PayrollRunResult{}, fmt.Errorf("enqueue payslip.finalized event for %s: %w", slipID, err)
		}
	}

	// The run header is derived from the payslips actually approved.
	approved, err := crud.Update(ctx, "PayrollRun", req.PayrollRunID, map[string]any{
		"status":                       runApproved,
		"total_gross":                  totals.gross,
		"total_deductions":             totals.deductions,
		"total_tax":                    totals.tax,
		"total_net":                    totals.net,
		"total_employer_benefits":      totals.employer,
		"total_employer_contributions": totals.contributions,
		"employee_count":               len(payslips),
		"approved_by":                  approver,
		"approved_at":                  time.Now().UTC(),
	})
	if err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}
	// The run is final and its accrual is in the ledger (journal_entry_id).
	if err := publishRunMove(ctx, p.outbox, events.PayrollRunApproved, req.TenantID, req.CompanyID, req.PayrollRunID, mergeRow(run, approved), runCalculated, runApproved,
		map[string]any{"journal_entry_id": journalEntryID, "approved_by": approver}); err != nil {
		return payrolltypes.PayrollRunResult{}, err
	}

	return payrolltypes.PayrollRunResult{
		Processed:      true,
		Status:         runApproved,
		PayslipCount:   len(payslips),
		TotalNetPay:    totals.net,
		JournalEntryID: journalEntryID,
	}, nil
}

// soleApproverError allows an owner or tenant admin to approve their own run
// only when no other user of the company may approve payroll.
func (p *payrollRunPort) soleApproverError(ctx context.Context) error {
	return p.soleApprover(ctx, "a payroll run must be approved by someone other than the user who ran it")
}

// soleApprover refuses, with refusal, a decision on the caller's own record
// unless they are the owner or tenant admin nobody else can stand in for.
func (p *payrollRunPort) soleApprover(ctx context.Context, refusal string) error {
	refused := apperr.Forbidden(refusal)
	scope := tenant.FromContext(ctx)
	if !isOwnerOrTenantAdmin(scope.Role) && !isOwnerOrTenantAdmin(scope.BaseRoleType) {
		return refused
	}
	others, err := plugincaps.CountCompanyApprovers(ctx, p.authz, plugincaps.AuthorizeRequest{
		UserID: scope.UserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Resource: "payrollrun", Action: plugincaps.ActionApprove,
	}, 1)
	if err != nil {
		if errors.Is(err, plugincaps.ErrApproverCountUnavailable) {
			return refused
		}
		return err
	}
	if others > 0 {
		return refused
	}
	return nil
}

// approverIsPaidOnRun reports whether one of the run's payslips is the
// approver's own (an employee of the company linked to the approving user).
func (p *payrollRunPort) approverIsPaidOnRun(ctx context.Context, companyID, approver string, slips []map[string]any) (bool, error) {
	own, err := p.ownEmployeeIDs(ctx, companyID, approver)
	if err != nil {
		return false, err
	}
	for _, slip := range slips {
		if own[conv.FirstString(slip, "employee_id")] {
			return true, nil
		}
	}
	return false, nil
}

func isOwnerOrTenantAdmin(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "tenant_admin":
		return true
	}
	return false
}

func (p *payrollRunPort) auditSelfApproval(ctx context.Context, runID string) {
	scope := tenant.FromContext(ctx)
	logging.DomainEvent(ctx, "payroll.run_self_approved",
		slog.String("payroll_run_id", runID),
		slog.String("approved_by", scope.UserID),
	)
	p.audit.Write(ctx, "PayrollRun", runID, "self_approve", map[string]any{
		"approved_by": scope.UserID,
		"role":        scope.Role,
	})
}
