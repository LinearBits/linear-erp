package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// accrualDate is the day a run's cost is booked on: its pay date, kept inside
// the pay period. December's wages paid in January are December's cost.
func accrualDate(payDate string, period payrollPeriod) string {
	day, err := time.Parse(time.DateOnly, payDate)
	switch {
	case err != nil || day.After(period.end):
		day = period.end
	case day.Before(period.start):
		day = period.start
	}
	return day.Format(time.DateOnly)
}

// bookingDate is the stored day a run's cost is booked on. A run made before
// payroll kept one is booked on its pay date.
func bookingDate(run map[string]any) string {
	return firstNonEmpty(dateOnly(run["accrual_date"]), dateOnly(run["pay_date"]))
}

// explainClosedPeriod says what to do when the ledger refuses a run's cost
// because its period is closed.
func explainClosedPeriod(err error, booked string) error {
	msg := apperr.ClientMessage(err)
	if !apperr.IsBadRequest(err) || !strings.Contains(strings.ToLower(msg), "period") {
		return err
	}
	return apperr.Validation(fmt.Sprintf(
		"this run's cost is booked on %s and the ledger refuses that day: %s. Change the booking date to an open one, then approve again", booked, msg))
}

// ChangeBookingDate moves the day a calculated run's cost is booked on, for a
// pay period that is closed in the ledger. An approved run is posted already.
func (p *payrollRunPort) ChangeBookingDate(ctx context.Context, req payrolltypes.PayrollBookingDateRequest) (payrolltypes.PayrollBookingDateResult, error) {
	var none payrolltypes.PayrollBookingDateResult
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return none, err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(req.AccrualDate))
	if err != nil {
		return none, apperr.Validation("accrual_date must be a YYYY-MM-DD date")
	}
	booked, was := day.Format(time.DateOnly), ""
	err = p.inTx(ctx, func(txCtx context.Context) error {
		run, status, err := lockRun(txCtx, p.crud, req.TenantID, req.CompanyID, req.PayrollRunID)
		if err != nil {
			return err
		}
		if status != runCalculated {
			return apperr.Validation(fmt.Sprintf("payroll run status %q keeps its booking date; only a calculated run's can change", status))
		}
		if start := dateOnly(run["period_start"]); booked < start {
			return apperr.Validation("the cost cannot be booked before the pay period starts (" + start + ")")
		}
		was = bookingDate(run)
		_, err = p.crud.Update(txCtx, payrolltypes.EntityPayrollRun, conv.FirstString(run, "id"), map[string]any{"accrual_date": booked})
		return err
	})
	if err != nil {
		return none, err
	}
	if was != booked {
		p.audit.Write(ctx, payrolltypes.EntityPayrollRun, req.PayrollRunID, "change_booking_date", map[string]any{"from": was, "to": booked})
	}
	return payrolltypes.PayrollBookingDateResult{AccrualDate: booked}, nil
}
