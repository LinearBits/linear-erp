package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxReturnReason = 500

// PayslipPaymentFailed records that a paid payslip's money came back: it posts
// the payment of that payslip the other way (Dr bank or cash / Cr payroll
// payable), so the net pay is owed again, and reopens the payslip to be paid
// another way. Nobody records it for their own pay, which would be paid twice.
func (p *payrollRunPort) PayslipPaymentFailed(ctx context.Context, req payrolltypes.PayslipPaymentFailedRequest) (payrolltypes.PayslipPaymentFailedResult, error) {
	var none payrolltypes.PayslipPaymentFailedResult
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return none, apperr.Forbidden("payroll payments require a company scope")
	}
	req.PayslipID, req.ReturnID, req.Reason = strings.TrimSpace(req.PayslipID), strings.TrimSpace(req.ReturnID), strings.TrimSpace(req.Reason)
	switch {
	case req.PayslipID == "":
		return none, apperr.Validation("payslip_id is required")
	case uuid.Validate(req.ReturnID) != nil:
		return none, apperr.Validation("return_id must be a UUID chosen by the caller")
	case req.Reason == "":
		return none, apperr.Validation("say why the payment failed")
	case utf8.RuneCountInString(req.Reason) > maxReturnReason:
		return none, apperr.Validation(fmt.Sprintf("the reason must be at most %d characters", maxReturnReason))
	}
	date := companyday.Today(ctx, p.crud, scope.CompanyID, time.Now())
	if raw := strings.TrimSpace(req.ReturnDate); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return none, apperr.Validation("return_date must be a YYYY-MM-DD date")
		}
		date = d
	}
	var out payrolltypes.PayslipPaymentFailedResult
	err := p.inTx(ctx, func(txCtx context.Context) error {
		var err error
		out, err = p.returnPayslipPayment(txCtx, scope, req, date)
		return err
	})
	if err != nil {
		return none, err
	}
	if !out.AlreadyRecorded {
		p.audit.Write(ctx, "Payslip", req.PayslipID, "payment_failed", map[string]any{
			"payroll_run_id": out.PayrollRunID, "return_id": out.ReturnID, "reason": req.Reason,
		})
	}
	return out, nil
}

func (p *payrollRunPort) returnPayslipPayment(ctx context.Context, scope tenant.Scope, req payrolltypes.PayslipPaymentFailedRequest, date time.Time) (payrolltypes.PayslipPaymentFailedResult, error) {
	var none payrolltypes.PayslipPaymentFailedResult
	crud := p.crud
	stored, err := crud.Get(ctx, "Payslip", req.PayslipID)
	if err != nil {
		return none, err
	}
	if stored == nil || conv.FirstString(stored, "company_id") != scope.CompanyID {
		return none, apperr.NotFound("Payslip", req.PayslipID)
	}
	runID := conv.FirstString(stored, "payroll_run_id")
	run, status, err := lockRun(ctx, crud, scope.TenantID, scope.CompanyID, runID)
	if err != nil {
		return none, err
	}
	payments, err := runPayments(ctx, crud, scope.CompanyID, runID)
	if err != nil {
		return none, err
	}
	decimals := runDecimals(run)
	if recorded := findRow(payments, req.ReturnID); recorded != nil {
		if conv.FirstString(recorded, "payslip_id") != req.PayslipID {
			return none, apperr.Conflict("return " + req.ReturnID + " was recorded for another payslip")
		}
		if strings.TrimSpace(req.ReturnDate) != "" && dateOnly(recorded["payment_date"]) != date.Format(time.DateOnly) {
			return none, apperr.Conflict("return " + req.ReturnID + " was recorded on another day")
		}
		return payrolltypes.PayslipPaymentFailedResult{
			ReturnID: req.ReturnID, PayrollRunID: runID, RunStatus: status, Amount: money.Round(conv.ToFloat64(recorded["amount"]), decimals),
			JournalEntryID: conv.FirstString(recorded, "journal_id"), AlreadyRecorded: true,
		}, nil
	}
	if status != runPaid && status != runPartlyPaid {
		return none, apperr.Validation(fmt.Sprintf("payroll run status %q has no payment to take back", status))
	}
	slips, err := approvedSlips(ctx, crud, run, scope.CompanyID)
	if err != nil {
		return none, err
	}
	slip := findRow(slips.paid, req.PayslipID)
	if slip == nil {
		return none, apperr.Conflict("this payslip is not paid; there is no payment to take back")
	}
	if err := p.notOwnPay(ctx, scope, conv.FirstString(slip, "employee_id"), "this is your own pay; someone else must record that it came back"); err != nil {
		return none, err
	}
	amount := money.Round(conv.ToFloat64(slip["net_pay"]), decimals)
	if amount <= 0 {
		return none, apperr.Validation("this payslip paid nothing out")
	}
	account, method, paidOn := paidBeforePaymentsWereKept(run, payments)
	payment := findRow(payments, conv.FirstString(slip, "payroll_payment_id"))
	var returns any
	if payment != nil {
		account, method, paidOn = conv.FirstString(payment, "payment_account_id"), conv.FirstString(payment, "method"), dateOnly(payment["payment_date"])
		returns = conv.FirstString(payment, "id")
	}
	if account == "" {
		account = payrollCashAccount
	}
	reopened := []map[string]any{slip}
	next := runPartlyPaid
	if money.ToMinor(owed(slips.paid, decimals), decimals) == money.ToMinor(amount, decimals) {
		// Nothing of the run is paid any more, payslips of nothing included.
		reopened, next = slips.paid, runApproved
	}
	booked := date.Format(time.DateOnly)
	if paidOn != "" && booked < paidOn {
		return none, apperr.Validation("the money cannot come back before it was paid (" + paidOn + ")")
	}
	if err := p.unsettleCommission(ctx, scope, reopened); err != nil {
		return none, err
	}
	journalID, err := p.postJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   scope.CompanyID,
		Date:        date,
		Description: "Payroll payment that came back: " + firstNonEmpty(conv.FirstString(run, "run_number"), runID),
		DedupeKey:   "payroll-payment-return:" + req.ReturnID,
		Lines: []plugincaps.JournalLine{
			{AccountID: account, Debit: amount, Description: "Payroll payment came back"},
			{AccountID: "payroll_payable", Credit: amount, Description: "Net pay owed again"},
		},
		ReferenceType:   "payroll_run",
		ReferenceID:     runID,
		ReferenceNumber: conv.FirstString(run, "run_number"),
		JournalType:     "payroll_payment",
	}, "payroll payment return journal")
	if err != nil {
		return none, err
	}
	if _, err := crud.Create(ctx, payrolltypes.EntityPayrollPayment, map[string]any{
		"id": req.ReturnID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "payroll_run_id": runID,
		"kind": payrolltypes.PaymentKindReturn, "method": method, "amount": amount, "payment_date": booked,
		"payment_account_id": account, "payslip_count": 1, "journal_id": optionalJournalID(journalID),
		"returns_payment_id": returns, "payslip_id": req.PayslipID, "reason": req.Reason, "created_by_id": scope.UserID,
	}); err != nil {
		return none, err
	}
	if err := p.reopenPayslips(ctx, scope, runID, reopened); err != nil {
		return none, err
	}
	if err := p.moveReturnedRun(ctx, scope, run, status, next); err != nil {
		return none, err
	}
	return payrolltypes.PayslipPaymentFailedResult{ReturnID: req.ReturnID, PayrollRunID: runID, RunStatus: next, Amount: amount, JournalEntryID: journalID}, nil
}

// paidBeforePaymentsWereKept is how a payslip without a recorded payment was
// paid: with its whole run, from the account and on the day the run says. Once
// one such payslip came back and was paid again, the run says how that one was
// paid, so the account is the one the first return went to and the day is no
// longer known.
func paidBeforePaymentsWereKept(run map[string]any, payments []map[string]any) (account, method, paidOn string) {
	for _, row := range payments {
		if conv.FirstString(row, "kind") == payrolltypes.PaymentKindReturn && conv.FirstString(row, "returns_payment_id") == "" {
			return conv.FirstString(row, "payment_account_id"), conv.FirstString(row, "method"), ""
		}
	}
	return conv.FirstString(run, "payment_account_id"), payrolltypes.PaymentMethodBank, dateOnly(run["payment_date"])
}

func (p *payrollRunPort) reopenPayslips(ctx context.Context, scope tenant.Scope, runID string, slips []map[string]any) error {
	for _, slip := range slips {
		id := conv.FirstString(slip, "id")
		if _, err := p.crud.Update(ctx, "Payslip", id, map[string]any{"status": payslipFinalized, "payroll_payment_id": nil, "paid_on": nil}); err != nil {
			return err
		}
		if err := events.PublishDomainEvent(ctx, nil, p.outbox, events.EntityStatusChanged, scope.TenantID, scope.CompanyID, id, "Payslip",
			events.MarkRecordChange(map[string]any{
				"payroll_run_id": runID, "employee_id": conv.FirstString(slip, "employee_id"), "status": payslipFinalized,
			}, events.RecordUpdated, payslipPaid, payslipFinalized)); err != nil {
			return fmt.Errorf("enqueue payslip status change for %s: %w", id, err)
		}
	}
	return nil
}

// moveReturnedRun takes the run back to partially paid, or to approved once no
// payment of it stands.
func (p *payrollRunPort) moveReturnedRun(ctx context.Context, scope tenant.Scope, run map[string]any, from, to string) error {
	if from == to {
		return nil
	}
	runID := conv.FirstString(run, "id")
	patch := map[string]any{"status": to}
	if to == runApproved {
		patch["payment_date"], patch["payment_account_id"] = nil, nil
		patch["payment_account_reference"], patch["payment_journal_id"] = nil, nil
	}
	if _, err := p.crud.Update(ctx, payrolltypes.EntityPayrollRun, runID, patch); err != nil {
		return err
	}
	return publishRunMove(ctx, p.outbox, events.EntityStatusChanged, scope.TenantID, scope.CompanyID, runID, run, from, to, nil)
}
