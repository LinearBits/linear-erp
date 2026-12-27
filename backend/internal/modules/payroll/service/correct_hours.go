package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const maxHoursInDay = 24

// correctedDay is a day of a timesheet payroll already pays from, and the
// employee whose hours it holds.
type correctedDay struct {
	types.PaidHours
	corrections int // pay items the timesheet already has, cancelled ones too
	day         time.Time
	sheet       map[string]any
	overtime    bool // whether the employee is paid extra hours
}

// PaidHours reads what an employee is paid for a day of an approved timesheet.
func (p *payrollRunPort) PaidHours(ctx context.Context, req types.PaidHoursRequest) (types.PaidHours, error) {
	day, err := p.correctedDay(ctx, p.crud.List, req.TimesheetID, req.WorkDate)
	return day.PaidHours, err
}

// CorrectPaidHours settles a day whose hours were wrong when payroll paid
// them. The payslip stays as it was issued: a draft pay item adds or takes
// back the difference, priced as payroll priced the hours (the hourly rate
// they were paid at, and the company's overtime rates; the limit of a week is
// not counted again). Asking for the hours the day already has is refused, so
// a repeated request writes nothing.
func (p *payrollRunPort) CorrectPaidHours(ctx context.Context, req types.CorrectPaidHoursRequest) (types.CorrectPaidHoursResult, error) {
	var none types.CorrectPaidHoursResult
	scope, err := payItemScope(ctx)
	if err != nil {
		return none, err
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return none, apperr.Validation("say why the hours are corrected")
	}
	if math.IsNaN(req.Hours) || req.Hours < 0 || req.Hours > maxHoursInDay {
		return none, apperr.Validation("a day has between 0 and 24 hours")
	}
	hours := math.Round(req.Hours*100) / 100
	var out types.CorrectPaidHoursResult
	err = p.inTx(ctx, func(txCtx context.Context) error {
		// The timesheet row orders corrections of one timesheet, and keeps it
		// from being reopened meanwhile.
		day, err := p.correctedDay(txCtx, p.crud.ListForUpdate, req.TimesheetID, req.WorkDate)
		if err != nil {
			return err
		}
		delta := math.Round((hours-day.Hours)*100) / 100
		if delta == 0 {
			return apperr.Conflict(fmt.Sprintf("this day is already paid as %g hours", day.Hours))
		}
		settings, err := hrsettings.Load(txCtx, p.crud, scope.CompanyID)
		if err != nil {
			return err
		}
		decimals, err := plugincaps.CompanyDecimals(txCtx, p.crud, scope.CompanyID)
		if err != nil {
			return err
		}
		rules, err := p.overtimeRulesOf(txCtx, scope.TenantID, scope.CompanyID, day, settings)
		if err != nil {
			return err
		}
		amount := money.Round(rules.dayPay(day, hours, decimals)-rules.dayPay(day, day.Hours, decimals), decimals)
		kind := types.PayItemEarning
		if amount < 0 {
			kind, amount = types.PayItemDeduction, -amount
		}
		if amount == 0 {
			return apperr.Validation("the difference is less than the smallest coin")
		}
		workDate, _ := time.Parse(time.DateOnly, day.WorkDate)
		out = types.CorrectPaidHoursResult{PayItemID: uuid.NewString(), Kind: kind, Amount: amount, HoursBefore: day.Hours, HoursAfter: hours}
		_, err = createRecord(txCtx, p.crud, types.EntityPayrollPayItem, map[string]any{
			"id": out.PayItemID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": day.EmployeeID,
			"name": fmt.Sprintf("Hours of %s corrected from %g to %g", workDate.Format("2 Jan 2006"), day.Hours, hours),
			"kind": kind, "amount": amount, "is_taxable": true, "books_to": types.PayItemBooksToExpense,
			// Due with the next run, whatever its period.
			"effective_date": day.WorkDate, "reason": reason, "status": types.PayItemDraft,
			"source_type": types.PayItemSourceTimesheet, "source_id": day.TimesheetID, "source_line": day.corrections + 1,
			"correction_date": day.WorkDate, "correction_hours": delta, "created_by_id": scope.UserID,
		})
		return err
	})
	if err != nil {
		return none, err
	}
	p.audit.Write(ctx, types.EntityPayrollPayItem, out.PayItemID, "correct_hours", map[string]any{
		"timesheet_id": req.TimesheetID, "work_date": req.WorkDate, "hours_before": out.HoursBefore, "hours_after": out.HoursAfter, "reason": reason,
	})
	return out, nil
}

type listRows func(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)

// correctedDay reads a day of a timesheet that payroll already pays from; the
// timesheet row is read with readSheet. One nothing was paid from is reopened
// instead, and only hourly staff are paid by the hour.
func (p *payrollRunPort) correctedDay(ctx context.Context, readSheet listRows, timesheetID, workDate string) (correctedDay, error) {
	var out correctedDay
	scope, err := payItemScope(ctx)
	if err != nil {
		return out, err
	}
	timesheetID = strings.TrimSpace(timesheetID)
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(workDate))
	if timesheetID == "" || err != nil {
		return out, apperr.Validation("choose the timesheet and the day (YYYY-MM-DD)")
	}
	company := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID}
	sheets, _, err := readSheet(ctx, "Timesheet", map[string]any{"id": timesheetID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true, "__full_row": true}, 1, 0)
	if err != nil {
		return out, err
	}
	if len(sheets) == 0 {
		return out, apperr.NotFound("Timesheet", timesheetID)
	}
	sheet := sheets[0]
	from, okFrom := mapDate(sheet, "period_start")
	to, okTo := mapDate(sheet, "period_end")
	if !okFrom || !okTo || day.Before(from) || day.After(to) {
		return out, apperr.Validation("the timesheet does not cover " + day.Format(time.DateOnly))
	}
	reopen := apperr.Conflict("payroll has not paid this timesheet yet; reopen it and correct the hours there")
	if !strings.EqualFold(mapString(sheet, "status"), "approved") {
		return out, reopen
	}
	employeeID := mapString(sheet, "employee_id")
	employee, err := p.crud.Get(ctx, "Employee", employeeID)
	if err != nil {
		return out, err
	}
	segments, err := loadPaySegments(ctx, p.pool, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		return out, err
	}
	paid := payOn(map[string]any{
		"salary_type": employee["salary_type"], "hourly_rate": employee["hourly_rate"], paySegmentsKey: segments[employeeID],
	}, day)
	rate, _ := mapFloatOK(paid, "hourly_rate")
	if !isHourly(paid) || rate <= 0 {
		return out, apperr.Validation(payrollEmployeeName(employee) + " is not paid by the hour; add a pay item instead")
	}
	currency, err := plugincaps.CompanyCurrency(ctx, p.crud, scope.CompanyID)
	if err != nil {
		return out, err
	}
	out.day, out.sheet, out.overtime = day, sheet, overtimeEligible(employee)
	out.PaidHours = types.PaidHours{
		TimesheetID: timesheetID, EmployeeID: employeeID, EmployeeName: payrollEmployeeName(employee),
		WorkDate: day.Format(time.DateOnly), HourlyRate: rate, Currency: currency,
	}

	paidIn, dayPaid, typed := "", false, false
	var manual, clocked float64
	err = scanRows(ctx, p.crud, "TimesheetEntry", company, map[string]any{"timesheet_id": timesheetID}, func(row map[string]any) error {
		entry, ok := readPayrollHoursEntry(row)
		// The run that paid the day itself, else one that paid the timesheet.
		if run := mapString(row, "paid_in_run_id"); run != "" && !dayPaid {
			paidIn, dayPaid = run, ok && entry.day.Equal(day)
		}
		if !ok || !timesheetEntryCounts(row) || !entry.day.Equal(day) {
			return nil
		}
		if entry.attendance {
			clocked += entry.hours
			return nil
		}
		typed = true
		manual += entry.hours
		return nil
	})
	if err != nil {
		return out, err
	}
	if paidIn == "" {
		return out, reopen
	}
	if out.HourlyRate, err = p.ratePaid(ctx, company, paidIn, employeeID, rate); err != nil {
		return out, err
	}
	if out.TimesheetHours = clocked; typed {
		out.TimesheetHours = manual
	}
	err = scanRows(ctx, p.crud, types.EntityPayrollPayItem, company, map[string]any{
		"source_type": types.PayItemSourceTimesheet, "source_id": timesheetID,
	}, func(row map[string]any) error {
		if conv.FirstString(row, "split_from_id") != "" {
			return nil
		}
		out.corrections++
		corrected, ok := mapDate(row, "correction_date")
		if ok && corrected.Equal(day) && mapString(row, "status") != types.PayItemCancelled {
			delta, _ := mapFloatOK(row, "correction_hours")
			out.CorrectedHours += delta
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	out.CorrectedHours = math.Round(out.CorrectedHours*100) / 100
	out.Hours = math.Round((out.TimesheetHours+out.CorrectedHours)*100) / 100
	return out, nil
}

// ratePaid is what a run paid the employee for an hour. A payslip from before
// payroll kept it, or one that paid hours at two rates, leaves the rate of the
// day.
func (p *payrollRunPort) ratePaid(ctx context.Context, company map[string]any, runID, employeeID string, onDay float64) (float64, error) {
	rate := onDay
	err := scanRows(ctx, p.crud, "Payslip", company, map[string]any{"payroll_run_id": runID, "employee_id": employeeID}, func(row map[string]any) error {
		if paid, ok := mapFloatOK(row, "hourly_rate"); ok && paid > 0 {
			rate = paid
		}
		return nil
	})
	return rate, err
}

// overtimeRulesOf are the rules payroll divides the hours of a day by.
func (p *payrollRunPort) overtimeRulesOf(ctx context.Context, tenantID, companyID string, day correctedDay, settings hrsettings.Settings) (overtimeRules, error) {
	rules := overtimeRules{settings: settings}
	if !day.overtime {
		rules.settings.OvertimeEnabled = false
	}
	if !rules.needsCalendar() {
		return rules, nil
	}
	port, err := pluginkit.NewPort(p.registry, pluginkit.HRCalendarCapability).Resolve(ctx)
	if err != nil {
		return rules, fmt.Errorf("company work calendar: %w", err)
	}
	rules.calendar, err = port.CompanyWorkCalendar(ctx, tenantID, companyID, day.day, day.day)
	return rules, err
}

// dayPay is what payroll pays for hours of a day.
func (r overtimeRules) dayPay(day correctedDay, hours float64, decimals int) float64 {
	extra, normal := 0.0, hours
	for _, w := range r.split(day.day, hours, r.limitOf(day.sheet), new(float64)) {
		if w.kind == normalHours {
			continue
		}
		line := overtimePay(w.kind, w.hours, day.HourlyRate, w.multiplier, decimals)
		extra += line.amount
		normal -= line.hours
	}
	return money.Round(normal*day.HourlyRate, decimals) + extra
}
