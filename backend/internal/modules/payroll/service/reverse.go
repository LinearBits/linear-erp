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
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReversePayrollRun undoes the approval of a run that was not paid yet: it
// posts the mirror of the accrual journal on the reversal date, takes the
// run's withholdings back off payroll's liabilities (refused when they were
// remitted meanwhile), cancels the payslips and frees the period, the
// timesheet hours, the pay items and the unpaid leave days for a corrected
// run. A paid run is corrected with a pay item in the next run instead.
func (p *payrollRunPort) ReversePayrollRun(ctx context.Context, req payrolltypes.ReversePayrollRunRequest) (payrolltypes.ReversePayrollRunResult, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.ReversePayrollRunResult{}, err
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return payrolltypes.ReversePayrollRunResult{}, apperr.Validation("a reason is required to reverse a payroll run")
	}
	var date time.Time
	if raw := strings.TrimSpace(req.ReversalDate); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return payrolltypes.ReversePayrollRunResult{}, apperr.Validation("reversal_date must be a YYYY-MM-DD date")
		}
		date = d
	}
	var out payrolltypes.ReversePayrollRunResult
	err := p.inTx(ctx, func(txCtx context.Context) error {
		crud := p.crud
		run, status, err := lockRun(txCtx, crud, req.TenantID, req.CompanyID, req.PayrollRunID)
		if err != nil {
			return err
		}
		if date.IsZero() {
			date = defaultReversalDate(run, companyday.Today(txCtx, crud, req.CompanyID, time.Now()))
		} else if accrued, err := time.Parse(time.DateOnly, bookingDate(run)); err == nil && date.Before(accrued) {
			return apperr.Validation("reversal_date cannot be before the run's booking date (" + accrued.Format(time.DateOnly) + ")")
		}
		switch status {
		case runApproved:
		case runPartlyPaid:
			return apperr.Validation("some employees of this run were paid already. Record their payments as failed if the money came back, or add a pay item to correct the run in the next one")
		case runPaid:
			return apperr.Validation("a paid payroll run cannot be reversed; add a pay item to correct it in the next run")
		default:
			return apperr.Validation(fmt.Sprintf("payroll run status %q cannot be reversed; only approved runs can be (cancel a run that is not approved)", status))
		}
		if err := checkStoredPayrollChronology(txCtx, crud, req.TenantID, req.CompanyID, run, false); err != nil {
			return err
		}
		slips, err := listPayslipsPaged(txCtx, crud, map[string]any{
			"payroll_run_id": req.PayrollRunID, "company_id": req.CompanyID, "__skip_total": true,
		})
		if err != nil {
			return err
		}
		decimals := runDecimals(run)
		totals := payrollAmounts{decimals: decimals}
		var finalized []map[string]any
		for _, slip := range slips {
			if !strings.EqualFold(conv.FirstString(slip, "status"), "finalized") {
				continue
			}
			a, err := payslipAmounts(slip, decimals)
			if err != nil {
				return err
			}
			totals = totals.plus(a)
			finalized = append(finalized, slip)
		}
		totals = totals.rounded()
		if err := releaseLiabilities(txCtx, crud, req.TenantID, req.CompanyID, totals); err != nil {
			return err
		}
		if lines := accrualLines(totals, []departmentCost{{amounts: totals}}); len(lines) > 0 {
			for i := range lines {
				lines[i].Debit, lines[i].Credit = lines[i].Credit, lines[i].Debit
			}
			number := firstNonEmpty(conv.FirstString(run, "run_number"), req.PayrollRunID)
			out.JournalEntryID, err = p.postJournal(txCtx, plugincaps.JournalEntryRequest{
				CompanyID:       req.CompanyID,
				Date:            date,
				Description:     "Reversal of payroll run " + number + ": " + req.Reason,
				DedupeKey:       "payroll-run-reversal:" + req.PayrollRunID,
				Lines:           lines,
				ReferenceType:   "payroll_run",
				ReferenceID:     req.PayrollRunID,
				ReferenceNumber: conv.FirstString(run, "run_number"),
				JournalType:     "payroll",
				CostSource:      plugincaps.CostSource{Reverses: "payroll-run:" + req.PayrollRunID},
			}, "payroll reversal journal")
			if err != nil {
				return err
			}
		}
		for _, slip := range finalized {
			if _, err := updateRecord(txCtx, crud, payrolltypes.EntityPayslip, slip, map[string]any{"status": "cancelled"}); err != nil {
				return err
			}
		}
		if err := p.restoreLoans(txCtx, req.CompanyID, req.PayrollRunID, date, totals.advanceRecovered, "Payroll run reversed", decimals); err != nil {
			return err
		}
		if err := releaseRunInputs(txCtx, p.pool, crud, req.CompanyID, req.PayrollRunID); err != nil {
			return err
		}
		notes := strings.TrimSpace(conv.FirstString(run, "notes"))
		reversal := fmt.Sprintf("Reversed on %s by %s: %s", date.Format(time.DateOnly), actorName(txCtx, crud, req.CompanyID), req.Reason)
		if notes != "" {
			reversal = notes + "\n" + reversal
		}
		reversed, err := crud.Update(txCtx, "PayrollRun", req.PayrollRunID, map[string]any{"status": runCancelled, "notes": reversal})
		if err != nil {
			return err
		}
		if err := publishMove(txCtx, p.outbox, events.PayrollRunReversed, payrolltypes.EntityPayrollRun, run, reversed,
			map[string]any{"journal_entry_id": out.JournalEntryID, "reason": req.Reason}); err != nil {
			return err
		}
		out.Reversed, out.PayslipCount = true, len(finalized)
		return nil
	})
	if err != nil {
		return payrolltypes.ReversePayrollRunResult{}, err
	}
	return out, nil
}

// defaultReversalDate dates a reversal nobody dated: today for the company,
// but never before the accrual it mirrors (a run is approved ahead of the day
// its cost is booked on; a reversal dated earlier would leave the ledger with
// negative payroll cost until then).
func defaultReversalDate(run map[string]any, today time.Time) time.Time {
	if accrued, err := time.Parse(time.DateOnly, bookingDate(run)); err == nil && accrued.After(today) {
		return accrued
	}
	return today
}

// actorName names the signed-in user in a note people read: the employee
// linked to them in the company, else their account's name or email.
func actorName(ctx context.Context, crud plugincaps.CRUDPort, companyID string) string {
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if userID == "" {
		return "the approval rules"
	}
	if employees, _, err := crud.List(ctx, "Employee", map[string]any{"company_id": companyID, "user_id": userID, "__skip_total": true}, 1, 0); err == nil {
		for _, e := range employees {
			if conv.FirstString(e, "user_id") != userID {
				continue
			}
			if name := plugincaps.EmployeeDisplayName(e); name != "" {
				return name
			}
		}
	}
	if user, err := crud.Get(ctx, "User", userID); err == nil && user != nil {
		if name := firstNonEmpty(conv.FirstString(user, "full_name"), conv.FirstString(user, "email")); name != "" {
			return name
		}
	}
	return "a payroll approver"
}

// releaseLiabilities takes a reversed run's amounts back off what payroll
// owes; an amount already remitted cannot be taken back.
func releaseLiabilities(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID string, totals payrollAmounts) error {
	amounts := runLiabilities(totals)
	for _, liability := range payrolltypes.Liabilities {
		amount := amounts[liability]
		if amount <= 0 {
			continue
		}
		row, err := lockLiability(ctx, crud, tenantID, companyID, liability)
		if err != nil {
			return err
		}
		d := totals.decimals
		outstanding, err := liabilityOutstanding(row, d)
		if err != nil {
			return err
		}
		if money.ToMinor(outstanding, d) < money.ToMinor(amount, d) {
			return apperr.Conflict(fmt.Sprintf("the run's %s (%.*f) was remitted meanwhile (%.*f still owed); correct the run in the next one", liability, d, amount, d, outstanding))
		}
		if _, err := updateRecord(ctx, crud, payrolltypes.EntityPayrollLiability, row, map[string]any{
			"outstanding": money.Round(outstanding-amount, d),
		}); err != nil {
			return err
		}
	}
	return nil
}
