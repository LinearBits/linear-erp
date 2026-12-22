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
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PayPayrollRun pays an approved run: it moves net pay accrued at approval out
// of the payroll payable account (Dr payroll payable / Cr bank or cash) and
// marks the payslips paid, in one transaction. A run may be paid in parts,
// each from its own account; it is paid once no payslip is left. A replay must
// match any payment details it explicitly supplies.
func (p *payrollRunPort) PayPayrollRun(ctx context.Context, req payrolltypes.PayPayrollRunRequest) (payrolltypes.PayPayrollRunResult, error) {
	var none payrolltypes.PayPayrollRunResult
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return none, err
	}
	if err := normalizePayment(&req); err != nil {
		return none, err
	}
	// Blank: today on the company's calendar, not the server's.
	paymentDate := companyday.Today(ctx, p.crud, req.CompanyID, time.Now())
	if raw := strings.TrimSpace(req.PaymentDate); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return none, apperr.Validation("payment_date must be a YYYY-MM-DD date")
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
		return none, err
	}
	return result, nil
}

func normalizePayment(req *payrolltypes.PayPayrollRunRequest) error {
	req.PaymentID, req.Reference = strings.TrimSpace(req.PaymentID), strings.TrimSpace(req.Reference)
	if req.PaymentID != "" && uuid.Validate(req.PaymentID) != nil {
		return apperr.Validation("payment_id must be a UUID chosen by the caller")
	}
	if len(req.PayslipIDs) > 0 && req.PaymentID == "" {
		return apperr.Validation("payment_id (a UUID chosen by the caller) is required to pay some of the payslips")
	}
	if utf8.RuneCountInString(req.Reference) > maxPaymentReference {
		return apperr.Validation(fmt.Sprintf("reference must be at most %d characters", maxPaymentReference))
	}
	switch req.PaymentMethod = strings.ToLower(strings.TrimSpace(req.PaymentMethod)); req.PaymentMethod {
	case "", payrolltypes.PaymentMethodBank, payrolltypes.PaymentMethodCash, payrolltypes.PaymentMethodOther:
		return nil
	}
	return apperr.Validation("payment_method must be bank, cash or other")
}

const maxPaymentReference = 120

// payrollCashAccount is the ledger's symbol for the company's payroll bank
// account, paid from when nobody chose another.
const payrollCashAccount = "cash_payroll"

// runSlips are a run's payslips by whether their net pay was paid out.
type runSlips struct {
	unpaid, paid []map[string]any
}

// owed is the net pay of the payslips, in the run's currency.
func owed(slips []map[string]any, decimals int) float64 {
	total := 0.0
	for _, slip := range slips {
		total += conv.ToFloat64(slip["net_pay"])
	}
	return money.Round(total, decimals)
}

// approvedSlips locks and reads the payslips approval journaled, and checks
// that they still add up to what the run accrued.
func approvedSlips(ctx context.Context, crud plugincaps.CRUDPort, run map[string]any, companyID string) (runSlips, error) {
	var out runSlips
	decimals := runDecimals(run)
	storedNet, valid := conv.AsFloat64(run["total_net"])
	if !valid || storedNet < 0 {
		return out, apperr.Validation("payroll run has invalid total_net")
	}
	slips, err := listPayslipsPaged(ctx, crud, map[string]any{
		"payroll_run_id": conv.FirstString(run, "id"), "company_id": companyID, "__skip_total": true,
	})
	if err != nil {
		return out, err
	}
	for _, slip := range slips {
		status := strings.ToLower(strings.TrimSpace(conv.FirstString(slip, "status")))
		if status != payslipFinalized && status != payslipPaid {
			continue
		}
		if net, valid := conv.AsFloat64(slip["net_pay"]); !valid || net < 0 {
			return out, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has invalid net pay")
		}
		if status == payslipPaid {
			out.paid = append(out.paid, slip)
		} else {
			out.unpaid = append(out.unpaid, slip)
		}
	}
	accrued, net := money.Round(storedNet, decimals), money.Round(owed(out.unpaid, decimals)+owed(out.paid, decimals), decimals)
	if money.ToMinor(accrued, decimals) != money.ToMinor(net, decimals) {
		return out, apperr.Conflict(fmt.Sprintf("payroll run net pay %.*f does not match its payslips (%.*f)", decimals, accrued, decimals, net))
	}
	status := strings.ToLower(strings.TrimSpace(conv.FirstString(run, "status")))
	if (status == runPaid && len(out.unpaid) > 0) || (status == runApproved && len(out.paid) > 0) {
		return out, apperr.Conflict("the payroll run and its payslips disagree on what was paid")
	}
	return out, nil
}

// Payslip statuses once their run is approved.
const (
	payslipFinalized = "finalized"
	payslipPaid      = "paid"
)

func (p *payrollRunPort) payPayrollRun(ctx context.Context, req payrolltypes.PayPayrollRunRequest, paymentDate time.Time) (payrolltypes.PayPayrollRunResult, error) {
	var none payrolltypes.PayPayrollRunResult
	crud := p.crud
	run, status, err := lockRun(ctx, crud, req.TenantID, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return none, err
	}
	if status != runApproved && status != runPartlyPaid && status != runPaid {
		return none, apperr.Validation(fmt.Sprintf("payroll run status %q cannot be paid; approve the run first", status))
	}
	if status == runPaid && req.PaymentID == "" {
		return paidRunReplay(ctx, crud, req, run, paymentDate)
	}
	slips, err := approvedSlips(ctx, crud, run, req.CompanyID)
	if err != nil {
		return none, err
	}
	payments, err := runPayments(ctx, crud, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return none, err
	}
	decimals := runDecimals(run)
	if recorded := findRow(payments, req.PaymentID); recorded != nil {
		if err := checkPaymentReplay(ctx, crud, req, recorded, payments, slips.paid, paymentDate); err != nil {
			return none, err
		}
		return payrolltypes.PayPayrollRunResult{
			Paid: status == runPaid, AlreadyPaid: true, Status: status, PaymentID: req.PaymentID,
			PayslipCount: int(conv.ToFloat64(recorded["payslip_count"])), TotalNetPay: money.Round(conv.ToFloat64(recorded["amount"]), decimals),
			RemainingCount: len(slips.unpaid), RemainingNet: owed(slips.unpaid, decimals),
			JournalEntryID: conv.FirstString(recorded, "journal_id"),
		}, nil
	}
	chosen, rest, err := choosePayslips(req.PayslipIDs, slips)
	if err != nil {
		return none, err
	}
	left := owed(rest, decimals)
	if left == 0 {
		// Payslips with nothing to pay out are settled with the last money.
		chosen, rest = append(chosen, rest...), nil
	}

	for _, slip := range chosen {
		if _, err := payslipAmounts(slip, decimals); err != nil {
			return none, err
		}
	}
	amount := owed(chosen, decimals)
	account, err := payrollPaymentAccount(ctx, crud, req.CompanyID, req.PaymentAccountID)
	if err != nil {
		return none, err
	}
	paymentID, dedupe := req.PaymentID, "payroll-payment:"+req.PaymentID
	if paymentID == "" {
		paymentID = uuid.NewString()
		dedupe = "payroll-payment:" + paymentID
		if len(payments) == 0 && status == runApproved {
			// A run paid whole, by a caller that names no payment.
			dedupe = "payroll-payment:" + req.PayrollRunID
		}
	}
	var journalEntryID string
	var settledBy any
	if amount > 0 {
		number := firstNonEmpty(conv.FirstString(run, "run_number"), req.PayrollRunID)
		journalEntryID, err = p.postJournal(ctx, plugincaps.JournalEntryRequest{
			CompanyID:   req.CompanyID,
			Date:        paymentDate,
			Description: "Payroll payment " + number,
			DedupeKey:   dedupe,
			Lines: []plugincaps.JournalLine{
				{AccountID: "payroll_payable", Debit: amount, Description: "Net pay paid to employees"},
				{AccountID: account, Credit: amount, Description: strings.TrimSpace("Payroll payment " + req.Reference)},
			},
			ReferenceType:   "payroll_run",
			ReferenceID:     req.PayrollRunID,
			ReferenceNumber: conv.FirstString(run, "run_number"),
			JournalType:     "payroll_payment",
		}, "payroll payment journal")
		if err != nil {
			return none, err
		}
		if _, err := crud.Create(ctx, payrolltypes.EntityPayrollPayment, map[string]any{
			"id": paymentID, "tenant_id": req.TenantID, "company_id": req.CompanyID, "payroll_run_id": req.PayrollRunID,
			"kind": payrolltypes.PaymentKindPayment, "method": firstNonEmpty(req.PaymentMethod, payrolltypes.PaymentMethodBank), "amount": amount,
			"payment_date": paymentDate.Format(time.DateOnly), "payment_account_id": account, "reference": optionalText(req.Reference),
			"payslip_count": len(chosen), "journal_id": optionalJournalID(journalEntryID), "created_by_id": tenant.FromContext(ctx).UserID,
		}); err != nil {
			return none, err
		}
		settledBy = paymentID
	} else {
		account, paymentID = "", ""
	}

	if err := p.markPayslipsPaid(ctx, req, chosen, settledBy, paymentDate, journalEntryID); err != nil {
		return none, err
	}
	next, event := runPaid, events.PayrollRunPaid
	if len(rest) > 0 {
		next, event = runPartlyPaid, events.EntityStatusChanged
	}
	paidRun, err := crud.Update(ctx, payrolltypes.EntityPayrollRun, req.PayrollRunID, map[string]any{
		"status":                    next,
		"payment_date":              paymentDate.Format(time.DateOnly),
		"payment_account_id":        account,
		"payment_account_reference": strings.TrimSpace(req.PaymentAccountID),
		"payment_journal_id":        optionalJournalID(journalEntryID),
	})
	if err != nil {
		return none, err
	}
	if next != status {
		if err := publishRunMove(ctx, p.outbox, event, req.TenantID, req.CompanyID, req.PayrollRunID, mergeRow(run, paidRun), status, next,
			map[string]any{"journal_entry_id": journalEntryID, "payment_date": paymentDate.Format(time.DateOnly)}); err != nil {
			return none, err
		}
	}
	return payrolltypes.PayPayrollRunResult{
		Paid: next == runPaid, Status: next, PaymentID: paymentID,
		PayslipCount: len(chosen), TotalNetPay: amount,
		RemainingCount: len(rest), RemainingNet: left,
		JournalEntryID: journalEntryID,
	}, nil
}

// markPayslipsPaid settles the payslips a payment covers.
func (p *payrollRunPort) markPayslipsPaid(ctx context.Context, req payrolltypes.PayPayrollRunRequest, slips []map[string]any, settledBy any, paymentDate time.Time, journalEntryID string) error {
	for _, slip := range slips {
		slipID := conv.FirstString(slip, "id")
		if _, err := p.crud.Update(ctx, "Payslip", slipID, map[string]any{
			"status": payslipPaid, "payroll_payment_id": settledBy, "paid_on": paymentDate.Format(time.DateOnly),
		}); err != nil {
			return err
		}
		if err := events.PublishDomainEvent(ctx, nil, p.outbox, events.PayslipPaid, req.TenantID, req.CompanyID, slipID, "Payslip",
			events.MarkRecordChange(map[string]any{
				"payroll_run_id":   req.PayrollRunID,
				"employee_id":      conv.FirstString(slip, "employee_id"),
				"net_pay":          conv.ToFloat64(slip["net_pay"]),
				"journal_entry_id": journalEntryID,
				"status":           payslipPaid,
			}, events.RecordUpdated, conv.FirstString(slip, "status"), payslipPaid),
		); err != nil {
			return fmt.Errorf("enqueue payslip.paid event for %s: %w", slipID, err)
		}
	}
	return nil
}

// choosePayslips splits a run's unpaid payslips into the ones to pay (all of
// them when ids is empty) and the rest.
func choosePayslips(ids []string, slips runSlips) (chosen, rest []map[string]any, err error) {
	if len(ids) == 0 {
		if len(slips.unpaid) == 0 {
			return nil, nil, apperr.Conflict("every payslip of this run is paid already")
		}
		return slips.unpaid, nil, nil
	}
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[strings.TrimSpace(id)] = true
	}
	for _, slip := range slips.paid {
		if want[conv.FirstString(slip, "id")] {
			return nil, nil, apperr.Conflict(firstNonEmpty(conv.FirstString(slip, "employee_name"), "a chosen employee") + " is paid already; refresh the run and choose again")
		}
	}
	for _, slip := range slips.unpaid {
		if want[conv.FirstString(slip, "id")] {
			chosen = append(chosen, slip)
		} else {
			rest = append(rest, slip)
		}
	}
	if len(chosen) != len(want) {
		return nil, nil, apperr.Validation("a chosen payslip is not an approved payslip of this run")
	}
	return chosen, rest, nil
}

// runPayments lists a run's payments and returned payments.
func runPayments(ctx context.Context, crud plugincaps.CRUDPort, companyID, runID string) ([]map[string]any, error) {
	const batch = pagination.InternalScanBatch
	var out []map[string]any
	for offset := int32(0); ; offset += batch {
		rows, _, err := crud.List(ctx, payrolltypes.EntityPayrollPayment, map[string]any{
			"payroll_run_id": runID, "company_id": companyID, "__skip_total": true,
		}, batch, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < batch {
			return out, nil
		}
	}
}

func findRow(rows []map[string]any, id string) map[string]any {
	for _, row := range rows {
		if id != "" && conv.FirstString(row, "id") == id {
			return row
		}
	}
	return nil
}

func optionalText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// checkPaymentReplay compares a repeated payment_id with the payment it made.
func checkPaymentReplay(ctx context.Context, crud plugincaps.CRUDPort, req payrolltypes.PayPayrollRunRequest, recorded map[string]any, payments, paid []map[string]any, paymentDate time.Time) error {
	conflict := apperr.Conflict("payment " + req.PaymentID + " was recorded with different payment details")
	if conv.FirstString(recorded, "kind") != payrolltypes.PaymentKindPayment ||
		(req.PaymentMethod != "" && conv.FirstString(recorded, "method") != req.PaymentMethod) ||
		(req.Reference != "" && conv.FirstString(recorded, "reference") != req.Reference) ||
		(strings.TrimSpace(req.PaymentDate) != "" && dateOnly(recorded["payment_date"]) != paymentDate.Format(time.DateOnly)) {
		return conflict
	}
	if ref := strings.TrimSpace(req.PaymentAccountID); ref != "" && ref != conv.FirstString(recorded, "payment_account_id") {
		account, err := findPayrollPaymentAccount(ctx, crud, req.CompanyID, ref)
		if err != nil {
			return err
		}
		if account == nil || conv.FirstString(account, "id") != conv.FirstString(recorded, "payment_account_id") {
			return conflict
		}
	}
	if len(req.PayslipIDs) == 0 {
		return nil
	}
	// What it paid, whether or not the money came back since.
	covered := map[string]bool{}
	for _, slip := range paid {
		if conv.FirstString(slip, "payroll_payment_id") == req.PaymentID {
			covered[conv.FirstString(slip, "id")] = true
		}
	}
	for _, row := range payments {
		if conv.FirstString(row, "returns_payment_id") == req.PaymentID {
			covered[conv.FirstString(row, "payslip_id")] = true
		}
	}
	for _, id := range req.PayslipIDs {
		if !covered[strings.TrimSpace(id)] {
			return conflict
		}
	}
	return nil
}

// paidRunReplay answers a repeated payment of a whole run.
func paidRunReplay(ctx context.Context, crud plugincaps.CRUDPort, req payrolltypes.PayPayrollRunRequest, run map[string]any, paymentDate time.Time) (payrolltypes.PayPayrollRunResult, error) {
	storedNet, valid := conv.AsFloat64(run["total_net"])
	if !valid || storedNet < 0 {
		return payrolltypes.PayPayrollRunResult{}, apperr.Validation("payroll run has invalid total_net")
	}
	if err := checkPayrollPaymentReplay(ctx, crud, req, run, paymentDate); err != nil {
		return payrolltypes.PayPayrollRunResult{}, err
	}
	return payrolltypes.PayPayrollRunResult{
		Paid: true, AlreadyPaid: true, Status: runPaid,
		PayslipCount:   int(conv.ToFloat64(run["employee_count"])),
		TotalNetPay:    money.Round(storedNet, runDecimals(run)),
		JournalEntryID: conv.FirstString(run, "payment_journal_id"),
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
	if storedAccount != "" && storedAccount != payrollCashAccount {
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
		return payrollCashAccount, nil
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
