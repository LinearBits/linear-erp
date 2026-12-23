package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Kinds and states of a paid day off (payroll_paid_days).
const (
	paidDayLeave     = "paid_leave"
	paidDayHoliday   = "holiday"
	paidDayPaid      = "paid"
	paidDayRecovered = "recovered"
)

// dayOff is a day off an hourly employee is paid for: hours are the
// company's working day less what their timesheets already have for the day.
type dayOff struct {
	kind      string
	requestID string
	day       time.Time
	hours     float64
	late      bool // before the period: leave approved after its own run
}

// paidDay is a day off an earlier run paid.
type paidDay struct {
	id     string
	day    time.Time
	amount float64
}

// daysOff are the days off a run pays hourly staff, and the paid leave days
// earlier runs paid whose leave has since been cancelled, which it takes back.
type daysOff struct {
	pay     map[string][]dayOff
	recover map[string][]paidDay
}

// hourlyDaysOff works out each hourly employee's paid days off. Leave counts
// from leaveFrom, so leave approved after its period's run is paid by the
// next one; holidays count in the period only, and only when the company pays
// them. A salary already covers both, so a day a salary payslip covered is
// left out for somebody who is hourly now.
func hourlyDaysOff(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	employees []map[string]any,
	leave map[string]map[time.Time]string,
	leaveFrom time.Time,
	period payrollPeriod,
	inputs payrollInputs,
) (daysOff, error) {
	out := daysOff{pay: map[string][]dayOff{}, recover: map[string][]paidDay{}}
	scope := map[string]any{"company_id": companyID, "tenant_id": tenantID}

	paid := map[string]map[time.Time]bool{}
	err := scanRows(ctx, crudPort, types.EntityPayrollPaidDay, scope, map[string]any{"status": paidDayPaid}, func(row map[string]any) error {
		day, okDay := mapDate(row, "paid_day")
		amount, okAmount := mapFloatOK(row, "amount")
		if !okDay || !okAmount {
			return fmt.Errorf("paid day %s has an invalid date or amount", mapString(row, "id"))
		}
		emp := mapString(row, "employee_id")
		if paid[emp] == nil {
			paid[emp] = map[time.Time]bool{}
		}
		paid[emp][day] = true
		if _, still := leave[emp][day]; !still && mapString(row, "kind") == paidDayLeave && !day.After(period.end) && !day.Before(inputs.unpaidLeave.from) {
			out.recover[emp] = append(out.recover[emp], paidDay{id: mapString(row, "id"), day: day, amount: amount})
		}
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("list paid days off: %w", err)
	}

	holidayPay := inputs.settings.HourlyHolidayPay
	due := map[string][]dayOff{}
	var ids, lateIDs []any
	first := period.start
	for _, emp := range employees {
		if !everHourly(emp) {
			continue
		}
		id := mapString(emp, "id")
		var days []dayOff
		late := false
		for _, day := range sortedDays(leave[id]) {
			if day.Before(leaveFrom) || day.After(period.end) || paid[id][day] || !employedOn(emp, day) || !isHourly(payOn(emp, day)) {
				continue
			}
			before := day.Before(period.start)
			late = late || before
			if day.Before(first) {
				first = day
			}
			days = append(days, dayOff{kind: paidDayLeave, requestID: leave[id][day], day: day, late: before})
		}
		if holidayPay != hrsettings.HolidayPayOff {
			for _, day := range sortedDays(inputs.calendar.Holidays) {
				if day.Before(period.start) || day.After(period.end) || inputs.calendar.Weekend[day.Weekday()] ||
					paid[id][day] || !employedOn(emp, day) || !isHourly(payOn(emp, day)) {
					continue
				}
				days = append(days, dayOff{kind: paidDayHoliday, day: day})
			}
		}
		if len(days) == 0 {
			continue
		}
		due[id] = days
		ids = append(ids, id)
		if late {
			lateIDs = append(lateIDs, id)
		}
	}
	if len(due) == 0 {
		return out, nil
	}

	recorded, err := recordedHours(ctx, crudPort, scope, ids, first, period.end)
	if err != nil {
		return out, fmt.Errorf("list timesheet hours of days off: %w", err)
	}
	salaried, err := salariedPeriods(ctx, crudPort, scope, lateIDs, first)
	if err != nil {
		return out, fmt.Errorf("list salary payslips: %w", err)
	}
	for id, days := range due {
		for _, d := range days {
			if d.late && coveredBy(salaried[id], d.day) {
				continue
			}
			d.hours = inputs.settings.StandardDailyHours
			if d.kind == paidDayLeave || holidayPay == hrsettings.HolidayPayWhenNotWorked {
				d.hours -= recorded[id][d.day]
			}
			if d.hours > 0 {
				out.pay[id] = append(out.pay[id], d)
			}
		}
	}
	return out, nil
}

// recordedHours sums, per employee and day, the hours any of their
// timesheets holds, whatever its state: a day somebody already typed in is
// paid by that timesheet, not a second time as leave. As in pay, a manual
// entry replaces the day's clocked one, and hours corrected after payroll paid
// them count as they were corrected.
func recordedHours(ctx context.Context, crudPort plugincaps.CRUDPort, scope map[string]any, employeeIDs []any, from, to time.Time) (map[string]map[time.Time]float64, error) {
	type hours struct {
		manual, clocked float64
		typed           bool
	}
	sums := map[string]map[time.Time]hours{}
	err := scanEmployees(ctx, crudPort, "TimesheetEntry", scope, employeeIDs, map[string]any{
		"work_date": map[string]any{"$gte": from.Format(time.DateOnly), "$lte": to.Format(time.DateOnly)},
	}, func(row map[string]any) error {
		if !timesheetEntryCounts(row) {
			return nil
		}
		entry, ok := readPayrollHoursEntry(row)
		if !ok {
			return fmt.Errorf("timesheet entry %s has an invalid work date or hours", entry.id)
		}
		if sums[entry.employeeID] == nil {
			sums[entry.employeeID] = map[time.Time]hours{}
		}
		h := sums[entry.employeeID][entry.day]
		if entry.attendance {
			h.clocked += entry.hours
		} else {
			h.manual += entry.hours
			h.typed = true
		}
		sums[entry.employeeID][entry.day] = h
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := map[string]map[time.Time]float64{}
	for emp, days := range sums {
		out[emp] = map[time.Time]float64{}
		for day, h := range days {
			if out[emp][day] = h.clocked; h.typed {
				out[emp][day] = h.manual
			}
		}
	}
	err = scanEmployees(ctx, crudPort, types.EntityPayrollPayItem, scope, employeeIDs, map[string]any{
		"source_type":     types.PayItemSourceTimesheet,
		"correction_date": map[string]any{"$gte": from.Format(time.DateOnly), "$lte": to.Format(time.DateOnly)},
	}, func(row map[string]any) error {
		if mapString(row, "status") == types.PayItemCancelled || mapString(row, "split_from_id") != "" {
			return nil
		}
		emp := mapString(row, "employee_id")
		day, okDay := mapDate(row, "correction_date")
		hours, okHours := mapFloatOK(row, "correction_hours")
		if !okDay || !okHours {
			return fmt.Errorf("correction %s has an invalid date or hours", mapString(row, "id"))
		}
		if out[emp] == nil {
			out[emp] = map[time.Time]float64{}
		}
		out[emp][day] = math.Round((out[emp][day]+hours)*100) / 100
		return nil
	})
	return out, err
}

// salariedPeriods are the periods live payslips paid the employees a salary for.
func salariedPeriods(ctx context.Context, crudPort plugincaps.CRUDPort, scope map[string]any, employeeIDs []any, from time.Time) (map[string][]payrollPeriod, error) {
	out := map[string][]payrollPeriod{}
	err := scanEmployees(ctx, crudPort, "Payslip", scope, employeeIDs, map[string]any{
		"period_end": map[string]any{"$gte": from.Format(time.DateOnly)},
		"status":     map[string]any{"$in": []any{"draft", "finalized", "paid"}},
	}, func(row map[string]any) error {
		if hourly, known := row["is_hourly"].(bool); !known || hourly {
			return nil
		}
		start, okStart := mapDate(row, "period_start")
		end, okEnd := mapDate(row, "period_end")
		if okStart && okEnd {
			emp := mapString(row, "employee_id")
			out[emp] = append(out[emp], payrollPeriod{start: start, end: end})
		}
		return nil
	})
	return out, err
}

func coveredBy(periods []payrollPeriod, day time.Time) bool {
	for _, p := range periods {
		if !day.Before(p.start) && !day.After(p.end) {
			return true
		}
	}
	return false
}

// scanEmployees reads every row of the employees, in groups of ids.
func scanEmployees(ctx context.Context, crudPort plugincaps.CRUDPort, entity string, scope map[string]any, employeeIDs []any, filter map[string]any, visit func(map[string]any) error) error {
	const chunk = 200
	for start := 0; start < len(employeeIDs); start += chunk {
		part := map[string]any{"employee_id": map[string]any{"$in": employeeIDs[start:min(start+chunk, len(employeeIDs))]}}
		for k, v := range filter {
			part[k] = v
		}
		if err := scanRows(ctx, crudPort, entity, scope, part, visit); err != nil {
			return err
		}
	}
	return nil
}

// scanRows reads every row of a company that matches the filter.
func scanRows(ctx context.Context, crudPort plugincaps.CRUDPort, entity string, scope, filter map[string]any, visit func(map[string]any) error) error {
	query := map[string]any{"__skip_total": true}
	for _, part := range []map[string]any{scope, filter} {
		for k, v := range part {
			if v != "" {
				query[k] = v
			}
		}
	}
	batch := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, entity, query, batch, offset)
		if err != nil {
			return err
		}
		for _, row := range page {
			if err := visit(row); err != nil {
				return err
			}
		}
		if len(page) < int(batch) {
			return nil
		}
	}
}

// timeOffPay is what an employee earns for days off: the days, their payslip
// lines and the total, in minor units of a currency with the given decimals.
type timeOffPay struct {
	amount float64
	days   []types.PayrollPaidDayDTO
	lines  []types.PayslipLineDTO
}

func payDaysOff(emp map[string]any, days []dayOff, decimals int) timeOffPay {
	var out timeOffPay
	add := func(name string, match func(dayOff) bool) {
		var count, hours, total float64
		for _, d := range days {
			rate, _ := mapFloatOK(payOn(emp, d.day), "hourly_rate")
			amount := money.Round(d.hours*rate, decimals)
			if !match(d) || amount <= 0 {
				continue
			}
			count++
			hours += d.hours
			total += amount
			out.days = append(out.days, types.PayrollPaidDayDTO{
				EmployeeID: mapString(emp, "id"), Kind: d.kind, LeaveRequestID: d.requestID,
				Day: d.day.Format(time.DateOnly), Hours: d.hours, Amount: amount,
			})
		}
		if count == 0 {
			return
		}
		total = money.Round(total, decimals)
		out.amount = money.Round(out.amount+total, decimals)
		out.lines = append(out.lines, types.PayslipLineDTO{
			Type: "earning", Name: fmt.Sprintf("%s (%s, %g h)", name, leaveDaysLabel(count), hours), Amount: total, Taxable: true,
		})
	}
	add("Paid leave", func(d dayOff) bool { return d.kind == paidDayLeave && !d.late })
	add("Paid leave of earlier periods", func(d dayOff) bool { return d.kind == paidDayLeave && d.late })
	add("Public holiday", func(d dayOff) bool { return d.kind == paidDayHoliday })
	return out
}

// takeBackPaidDays takes paid leave that was cancelled after it was paid off
// this pay, day by day while the pay covers it; the rest wait for the next run.
func (a *leaveAdjustment) takeBackPaidDays(days []paidDay, available float64) {
	for _, day := range days {
		total := money.Round(a.takenBackAmount+day.amount, a.decimals)
		if money.ToMinor(total, a.decimals) > money.ToMinor(available, a.decimals) {
			return
		}
		a.takenBackDays++
		a.takenBackAmount = total
		a.takenBackIDs = append(a.takenBackIDs, day.id)
	}
}

// recordPaidDays writes, in the run's payslip transaction, the days off a
// payslip pays and marks the earlier ones it takes back. A day another run
// changed meanwhile fails the calculation.
func recordPaidDays(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID, payslipID string, days []types.PayrollPaidDayDTO, takenBack []string) error {
	for _, d := range days {
		if _, err := crudPort.Create(ctx, types.EntityPayrollPaidDay, map[string]any{
			"id":               uuid.New().String(),
			"tenant_id":        tenantID,
			"company_id":       companyID,
			"employee_id":      d.EmployeeID,
			"kind":             d.Kind,
			"leave_request_id": nullIfEmpty(d.LeaveRequestID),
			"paid_day":         d.Day,
			"hours":            d.Hours,
			"amount":           d.Amount,
			"status":           paidDayPaid,
			"payroll_run_id":   runID,
			"payslip_id":       payslipID,
		}); err != nil {
			return fmt.Errorf("record paid day off %s: %w", d.Day, err)
		}
	}
	if len(takenBack) == 0 {
		return nil
	}
	in := make([]any, len(takenBack))
	for i, id := range takenBack {
		in[i] = id
	}
	rows, _, err := crudPort.ListForUpdate(ctx, types.EntityPayrollPaidDay, map[string]any{"id": map[string]any{"$in": in}, "__skip_total": true}, int32(len(in)), 0)
	if err != nil {
		return err
	}
	if len(rows) != len(in) {
		return apperr.Conflict("paid leave of this run changed meanwhile; cancel this run and run payroll again")
	}
	for _, row := range rows {
		if mapString(row, "status") != paidDayPaid {
			return apperr.Conflict("paid leave of this run was taken back by another run meanwhile; cancel this run and run payroll again")
		}
		if _, err := crudPort.Update(ctx, types.EntityPayrollPaidDay, mapString(row, "id"), map[string]any{
			"status": paidDayRecovered, "recovered_in_run_id": runID,
		}); err != nil {
			return err
		}
	}
	return nil
}
