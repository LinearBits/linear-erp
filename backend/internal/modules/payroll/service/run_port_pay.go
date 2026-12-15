package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// PayPayrollRun pays an approved run: it moves the net pay accrued at approval
// out of the payroll payable account (Dr payroll payable / Cr bank or cash)
// and marks the run and its payslips paid, in one transaction. A replay must
// match any payment details it explicitly supplies.
func (p *payrollRunPort) PayPayrollRun(ctx context.Context, req payrolltypes.PayPayrollRunRequest) (payrolltypes.PayPayrollRunResult, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	// Blank: today on the company's calendar, not the server's.
	paymentDate := companyday.Today(ctx, p.crud, req.CompanyID, time.Now())
	if raw := strings.TrimSpace(req.PaymentDate); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return payrolltypes.PayPayrollRunResult{}, apperr.Validation("payment_date must be a YYYY-MM-DD date")
		}
		paymentDate = d
	}
	var result payrolltypes.PayPayrollRunResult
	err := p.inTx(ctx, func(txCtx context.Context) error {
		var err error
		result, err = p.payPayrollRun(txCtx, req, paymentDate)
		return err
	})
	if err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	return result, nil
}

func (p *payrollRunPort) payPayrollRun(ctx context.Context, req payrolltypes.PayPayrollRunRequest, paymentDate time.Time) (payrolltypes.PayPayrollRunResult, error) {
	crud := p.crud
	run, status, err := lockRun(ctx, crud, req.TenantID, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	decimals := runDecimals(run)
	switch status {
	case runPaid, runApproved:
	default:
		return payrolltypes.PayPayrollRunResult{}, apperr.Validation(fmt.Sprintf("payroll run status %q cannot be paid; approve the run first", status))
	}
	storedNet, valid := conv.AsFloat64(run["total_net"])
	if !valid || storedNet < 0 {
		return payrolltypes.PayPayrollRunResult{}, apperr.Validation("payroll run has invalid total_net")
	}
	accrued := money.Round(storedNet, decimals)
	if status == runPaid {
		if err := checkPayrollPaymentReplay(ctx, crud, req, run, paymentDate); err != nil {
			return payrolltypes.PayPayrollRunResult{}, err
		}
		return payrolltypes.PayPayrollRunResult{
			Paid: true, AlreadyPaid: true,
			PayslipCount:   int(conv.ToFloat64(run["employee_count"])),
			TotalNetPay:    accrued,
			JournalEntryID: conv.FirstString(run, "payment_journal_id"),
		}, nil
	}

	allSlips, err := listPayslipsPaged(ctx, crud, map[string]any{
		"payroll_run_id": req.PayrollRunID,
		"company_id":     req.CompanyID,
		"__skip_total":   true,
	})
	if err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	// Only the payslips approval journaled (finalized) are owed.
	var slips []map[string]any
	var net float64
	for _, slip := range allSlips {
		if !strings.EqualFold(strings.TrimSpace(conv.FirstString(slip, "status")), "finalized") {
			continue
		}
		a, err := payslipAmounts(slip, decimals)
		if err != nil {
			return payrolltypes.PayPayrollRunResult{}, err
		}
		net += a.net
		slips = append(slips, slip)
	}
	net = money.Round(net, decimals)
	if money.ToMinor(accrued, decimals) != money.ToMinor(net, decimals) {
		return payrolltypes.PayPayrollRunResult{}, apperr.Validation(fmt.Sprintf("payroll run net pay %.*f does not match its payslips (%.*f)", decimals, accrued, decimals, net))
	}

	var journalEntryID, paymentAccount string
	if net > 0 {
		paymentAccount, err = payrollPaymentAccount(ctx, crud, req.CompanyID, req.PaymentAccountID)
		if err != nil {
			return payrolltypes.PayPayrollRunResult{}, err
		}
		journalEntryID, err = p.postJournal(ctx, plugincaps.JournalEntryRequest{
			CompanyID:   req.CompanyID,
			Date:        paymentDate,
			Description: "Payroll payment " + firstNonEmpty(conv.FirstString(run, "run_number"), req.PayrollRunID),
			DedupeKey:   "payroll-payment:" + req.PayrollRunID,
			Lines: []plugincaps.JournalLine{
				{AccountID: "payroll_payable", Debit: net, Description: "Net pay paid to employees"},
				{AccountID: paymentAccount, Credit: net, Description: "Payroll payment"},
			},
			ReferenceType:   "payroll_run",
			ReferenceID:     req.PayrollRunID,
			ReferenceNumber: conv.FirstString(run, "run_number"),
			JournalType:     "payroll_payment",
		}, "payroll payment journal")
		if err != nil {
			return payrolltypes.PayPayrollRunResult{}, err
		}
	}

	for _, slip := range slips {
		slipID := conv.FirstString(slip, "id")
		if _, err := crud.Update(ctx, "Payslip", slipID, map[string]any{"status": "paid"}); err != nil {
			return payrolltypes.PayPayrollRunResult{}, err
		}
		if err := events.PublishDomainEvent(ctx, nil, p.outbox, events.PayslipPaid, req.TenantID, req.CompanyID, slipID, "Payslip",
			events.MarkRecordChange(map[string]any{
				"payroll_run_id":   req.PayrollRunID,
				"employee_id":      conv.FirstString(slip, "employee_id"),
				"net_pay":          conv.ToFloat64(slip["net_pay"]),
				"journal_entry_id": journalEntryID,
				"status":           "paid",
			}, events.RecordUpdated, conv.FirstString(slip, "status"), "paid"),
		); err != nil {
			return payrolltypes.PayPayrollRunResult{}, fmt.Errorf("enqueue payslip.paid event for %s: %w", slipID, err)
		}
	}
	if _, err := crud.Update(ctx, "PayrollRun", req.PayrollRunID, map[string]any{
		"status":                    runPaid,
		"payment_date":              paymentDate.Format(time.DateOnly),
		"payment_account_id":        paymentAccount,
		"payment_account_reference": strings.TrimSpace(req.PaymentAccountID),
		"payment_journal_id":        optionalJournalID(journalEntryID),
	}); err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	if err := publishRunMove(ctx, p.outbox, events.PayrollRunPaid, req.TenantID, req.CompanyID, req.PayrollRunID, run, runApproved, runPaid,
		map[string]any{"journal_entry_id": journalEntryID, "payment_date": paymentDate.Format(time.DateOnly)}); err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	return payrolltypes.PayPayrollRunResult{
		Paid:           true,
		PayslipCount:   len(slips),
		TotalNetPay:    net,
		JournalEntryID: journalEntryID,
	}, nil
}

func checkPayrollPaymentReplay(ctx context.Context, crud plugincaps.CRUDPort, req payrolltypes.PayPayrollRunRequest, run map[string]any, paymentDate time.Time) error {
	requestedAccount := strings.TrimSpace(req.PaymentAccountID)
	checkDate := strings.TrimSpace(req.PaymentDate) != ""
	if !checkDate && requestedAccount == "" {
		return nil
	}
	storedDate := dateOnly(run["payment_date"])
	if storedDate == "" {
		return apperr.Conflict("this payroll run was paid without recorded payment details; the requested payout cannot be verified")
	}
	conflict := "this payroll run was already paid with different payment details"
	if checkDate && storedDate != paymentDate.Format(time.DateOnly) {
		return apperr.Conflict(conflict)
	}
	storedAccount := conv.FirstString(run, "payment_account_id")
	if requestedAccount == "" || requestedAccount == storedAccount || requestedAccount == conv.FirstString(run, "payment_account_reference") {
		return nil
	}
	if storedAccount != "" && storedAccount != "cash_payroll" {
		account, err := findPayrollPaymentAccount(ctx, crud, req.CompanyID, requestedAccount)
		if err != nil {
			return err
		}
		if account != nil && conv.FirstString(account, "id") == storedAccount {
			return nil
		}
	}
	return apperr.Conflict(conflict)
}

// payrollPaymentAccount is the account net pay is paid from: the company's
// payroll bank account, or the caller's choice (account id or code), which
// must be an active cash or bank account of the company.
func payrollPaymentAccount(ctx context.Context, crud plugincaps.CRUDPort, companyID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "cash_payroll", nil
	}
	account, err := findPayrollPaymentAccount(ctx, crud, companyID, ref)
	if err != nil {
		return "", err
	}
	if account == nil {
		return "", apperr.Validation(fmt.Sprintf("payment account %q is not in the company's chart of accounts", ref))
	}
	if v, ok := account["is_active"]; ok && v != nil && !conv.ToBool(v) {
		return "", apperr.Validation(fmt.Sprintf("payment account %q is inactive", ref))
	}
	subtype := strings.ToLower(strings.TrimSpace(conv.FirstString(account, "account_subtype")))
	if !strings.EqualFold(conv.FirstString(account, "account_type"), "asset") || (subtype != "cash" && subtype != "bank") {
		return "", apperr.Validation("payroll is paid from a cash or bank account")
	}
	return conv.FirstString(account, "id"), nil
}

func findPayrollPaymentAccount(ctx context.Context, crud plugincaps.CRUDPort, companyID, ref string) (map[string]any, error) {
	rows, _, err := crud.List(ctx, "Account", map[string]any{"company_id": companyID, "account_code": ref}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		rows, _, err = crud.List(ctx, "Account", map[string]any{"company_id": companyID, "id": ref}, 1, 0)
		if err != nil || len(rows) == 0 {
			return nil, err
		}
	}
	return rows[0], nil
}
