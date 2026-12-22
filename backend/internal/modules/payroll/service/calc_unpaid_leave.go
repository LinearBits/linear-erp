package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Payroll leave day states (payroll_leave_days.status).
const (
	leaveDayDeducted = "deducted"
	leaveDayRefunded = "refunded"
)

// approvedLeave is what payroll knows about each employee's leave: the
// approved working days that cost pay and those that do not (the leave
// request each belongs to), and the days earlier runs deducted and did not
// refund.
type approvedLeave struct {
	approved map[string]map[time.Time]string
	paid     map[string]map[time.Time]string
	deducted map[string]map[time.Time]deductedLeaveDay
	// from is the first day the requests were read from. A day before it, which
	// only a final run settled, is not known to be cancelled.
	from time.Time
}

type deductedLeaveDay struct {
	id     string
	amount float64
}

// leaveAdjustment is a payslip's unpaid leave: the days it deducts (this
// period's and earlier days approved after their run) and the earlier
// deductions it refunds because their leave is no longer approved.
type leaveAdjustment struct {
	currentDays     float64
	currentAmount   float64
	lateDays        float64
	lateAmount      float64
	refundDays      float64
	refundAmount    float64
	deductions      []types.PayrollLeaveDayDTO
	refundedLeaveID []string // payroll_leave_days ids
	// Paid leave that was cancelled after hourly staff were paid for it.
	takenBackDays   float64
	takenBackAmount float64
	takenBackIDs    []string // payroll_paid_days ids
	// decimals of the payroll currency the amounts are rounded to.
	decimals int
}

func (a leaveAdjustment) deductedDays() float64 { return a.currentDays + a.lateDays + a.takenBackDays }

// laterAmount is what leave of earlier periods takes off this pay.
func (a leaveAdjustment) laterAmount() float64 {
	return money.Round(a.lateAmount+a.takenBackAmount, a.decimals)
}
func (a leaveAdjustment) deductedAmount() float64 {
	return money.Round(a.currentAmount+a.laterAmount(), a.decimals)
}

// payrollLeaveLookback is the first day payroll deducts unpaid leave from
// (unpaid): the start of the company's first live regular run, or of this
// one. Leave before the company ran payroll here was never paid here. paid is
// the same for the leave of hourly staff, from the first run that paid it.
func payrollLeaveLookback(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID string, period payrollPeriod) (unpaid, paid time.Time, err error) {
	unpaid, paid = period.start, period.start
	filter := map[string]any{
		"company_id":   companyID,
		"status":       map[string]any{"$in": []any{runCalculated, runApproved, runPartlyPaid, runPaid}},
		"period_start": map[string]any{"$lt": period.start.Format(time.DateOnly)},
		"__skip_total": true,
	}
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	batch := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "PayrollRun", filter, batch, offset)
		if err != nil {
			return unpaid, paid, fmt.Errorf("list payroll runs: %w", err)
		}
		for _, run := range page {
			if mapString(run, "id") == runID || runTypeOf(run) != types.RunTypeRegular {
				continue
			}
			d, ok := mapDate(run, "period_start")
			if !ok {
				continue
			}
			if d.Before(unpaid) {
				unpaid = d
			}
			if d.Before(paid) && mapBool(run, "pays_hourly_leave") {
				paid = d
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	return unpaid, paid, nil
}

// payrollApprovedLeave loads, per employee, the working days (weekends and
// company holidays excluded) of approved leave in [from, to], and the
// deductions of unpaid leave not refunded yet. Leave is unpaid when the request says so
// (raw_payload.deduct_pay, what the company's leave policy decided when it
// was sent), else when its type is unpaid (is_paid=false).
func payrollApprovedLeave(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	from, to time.Time,
	cal workCalendar,
) (approvedLeave, error) {
	out := approvedLeave{from: from, approved: map[string]map[time.Time]string{}, paid: map[string]map[time.Time]string{}, deducted: map[string]map[time.Time]deductedLeaveDay{}}
	scoped := func(f map[string]any) map[string]any {
		f["company_id"] = companyID
		if tenantID != "" {
			f["tenant_id"] = tenantID
		}
		f["__skip_total"] = true
		return f
	}
	batch := int32(pagination.InternalScanBatch)

	deductedFilter := scoped(map[string]any{"status": leaveDayDeducted})
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "PayrollLeaveDay", deductedFilter, batch, offset)
		if err != nil {
			return out, fmt.Errorf("list deducted leave days: %w", err)
		}
		for _, row := range page {
			day, ok := mapDate(row, "leave_day")
			if !ok || mapString(row, "status") != leaveDayDeducted {
				continue
			}
			amount, ok := mapFloatOK(row, "amount")
			if !ok {
				return out, fmt.Errorf("deducted leave day %s has an amount that is not a number (%v)", mapString(row, "id"), row["amount"])
			}
			emp := mapString(row, "employee_id")
			if out.deducted[emp] == nil {
				out.deducted[emp] = map[time.Time]deductedLeaveDay{}
			}
			out.deducted[emp][day] = deductedLeaveDay{id: mapString(row, "id"), amount: amount}
		}
		if len(page) < int(batch) {
			break
		}
	}

	unpaidTypes := map[string]bool{}
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "LeaveType", scoped(map[string]any{"is_paid": false}), batch, offset)
		if err != nil {
			return out, fmt.Errorf("list unpaid leave types: %w", err)
		}
		for _, lt := range page {
			if paid, ok := lt["is_paid"].(bool); ok && !paid {
				unpaidTypes[mapString(lt, "id")] = true
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	filter := scoped(map[string]any{
		"status":     "approved",
		"start_date": map[string]any{"$lte": to.Format(time.DateOnly)},
		"end_date":   map[string]any{"$gte": from.Format(time.DateOnly)},
	})
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "LeaveRequest", filter, batch, offset)
		if err != nil {
			return out, fmt.Errorf("list approved leave: %w", err)
		}
		for _, lr := range page {
			if !strings.EqualFold(strings.TrimSpace(mapString(lr, "status")), "approved") {
				continue
			}
			deducts := unpaidTypes[mapString(lr, "leave_type_id")]
			if ruled, ok := leaveDeductsPay(lr); ok {
				deducts = ruled
			}
			days := out.paid
			if deducts {
				days = out.approved
			}
			start, okFrom := mapDate(lr, "start_date")
			end, okTo := mapDate(lr, "end_date")
			if !okFrom || !okTo {
				continue
			}
			if start.Before(from) {
				start = from
			}
			if end.After(to) {
				end = to
			}
			emp := mapString(lr, "employee_id")
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				if !cal.IsWorkingDay(d) {
					continue
				}
				if days[emp] == nil {
					days[emp] = map[time.Time]string{}
				}
				days[emp][d] = mapString(lr, "id")
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	return out, nil
}

// workingDays counts the days in [from, to] that are neither weekend days nor
// company holidays.
func workingDays(from, to time.Time, cal workCalendar) int {
	n := 0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if cal.IsWorkingDay(d) {
			n++
		}
	}
	return n
}

// employedOn reports whether day is between the employee's hire_date and
// termination_date.
func employedOn(emp map[string]any, day time.Time) bool {
	if hired, ok := mapDate(emp, "hire_date"); ok && day.Before(hired) {
		return false
	}
	if left, ok := mapDate(emp, "termination_date"); ok && day.After(left) {
		return false
	}
	return true
}

// unpaidLeaveDayRate is what a day of unpaid leave costs: the full-period
// salary over the period's working days, or, on the company's 30-day basis
// (Settings > HR & payroll), a month's salary over 30. 0 when the period has
// no working day.
func unpaidLeaveDayRate(fullPeriodSalary float64, period payrollPeriod, inputs payrollInputs) float64 {
	if inputs.settings.UnpaidLeaveDayBasis == hrsettings.DayBasisCalendar30 {
		if months := period.months(); months > 0 {
			return fullPeriodSalary / (months * 30)
		}
		return 0
	}
	working := workingDays(period.start, period.end, inputs.calendar)
	if working == 0 {
		return 0
	}
	return fullPeriodSalary / float64(working)
}

// unpaidLeaveAdjustment is the salary an employee does not earn for unpaid
// leave in this run. A day is priced at unpaidLeaveDayRate of its own salary:
//   - this period's approved days while employed, up to the period's pay;
//   - earlier approved days no run deducted (leave approved after its run),
//     while the pay still covers them (the rest wait for the next run);
//   - earlier deductions whose leave is no longer approved are refunded at
//     the amount deducted.
func unpaidLeaveAdjustment(emp map[string]any, periodBase float64, period payrollPeriod, inputs payrollInputs) leaveAdjustment {
	d := inputs.decimals
	adj := leaveAdjustment{decimals: d}
	id := mapString(emp, "id")
	approved := inputs.unpaidLeave.approved[id]
	deducted := inputs.unpaidLeave.deducted[id]

	for _, day := range sortedDays(deducted) {
		if day.After(period.end) || day.Before(inputs.unpaidLeave.from) {
			continue
		}
		if _, still := approved[day]; still {
			continue
		}
		adj.refundDays++
		adj.refundAmount += deducted[day].amount
		adj.refundedLeaveID = append(adj.refundedLeaveID, deducted[day].id)
	}
	adj.refundAmount = money.Round(adj.refundAmount, d)

	if periodBase <= 0 {
		return adj
	}
	rateOn := func(day time.Time) float64 {
		pay := payOn(emp, day)
		salary, _ := mapFloatOK(pay, "salary")
		if isHourly(pay) {
			return 0
		}
		return unpaidLeaveDayRate(monthlySalary(salary, mapString(pay, "salary_type"))*period.months(), period, inputs)
	}
	from, to := period.employedWindow(emp)
	var current, late []time.Time
	for _, day := range sortedDays(approved) {
		if _, done := deducted[day]; done || day.After(period.end) || !(rateOn(day) > 0) {
			continue
		}
		switch {
		case !day.Before(period.start):
			if !day.Before(from) && !day.After(to) {
				current = append(current, day)
			}
		case employedOn(emp, day):
			late = append(late, day)
		}
	}

	// Cumulative rounding: n days cost round(n × rate), so a period of
	// unpaid leave costs exactly its salary. earlier is the exact cost of the
	// days taken at the rates before this one.
	var n int
	var rate, earlier, total float64
	take := func(day time.Time, limit float64) bool {
		if r := rateOn(day); r != rate {
			earlier, n, rate = earlier+float64(n)*rate, 0, r
		}
		amount := money.Round(money.Round(earlier+float64(n+1)*rate, d)-money.Round(earlier+float64(n)*rate, d), d)
		if amount <= 0 || money.ToMinor(total+amount, d) > money.ToMinor(limit, d) {
			return false
		}
		n++
		total = money.Round(total+amount, d)
		adj.deductions = append(adj.deductions, types.PayrollLeaveDayDTO{
			EmployeeID: id, LeaveRequestID: approved[day], Day: day.Format(time.DateOnly), Amount: amount,
		})
		return true
	}
	for _, day := range current {
		if !take(day, periodBase) {
			break
		}
		adj.currentDays++
		adj.currentAmount = total
	}
	for _, day := range late {
		if !take(day, periodBase+adj.refundAmount) {
			break
		}
		adj.lateDays++
	}
	adj.lateAmount = money.Round(total-adj.currentAmount, d)
	return adj
}

func sortedDays[V any](days map[time.Time]V) []time.Time {
	out := make([]time.Time, 0, len(days))
	for d := range days {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// recordLeaveDays writes, in the run's payslip transaction, the unpaid leave
// days a payslip deducts and marks the earlier deductions it refunds. A day
// another run deducted or refunded meanwhile fails the calculation.
func recordLeaveDays(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID, payslipID string, deductions []types.PayrollLeaveDayDTO, refunds []string) error {
	for _, d := range deductions {
		if _, err := crudPort.Create(ctx, "PayrollLeaveDay", map[string]any{
			"id":               uuid.New().String(),
			"tenant_id":        tenantID,
			"company_id":       companyID,
			"employee_id":      d.EmployeeID,
			"leave_request_id": nullIfEmpty(d.LeaveRequestID),
			"leave_day":        d.Day,
			"payroll_run_id":   runID,
			"payslip_id":       payslipID,
			"amount":           d.Amount,
			"status":           leaveDayDeducted,
		}); err != nil {
			return fmt.Errorf("record unpaid leave day %s: %w", d.Day, err)
		}
	}
	if len(refunds) == 0 {
		return nil
	}
	in := make([]any, len(refunds))
	for i, id := range refunds {
		in[i] = id
	}
	rows, _, err := crudPort.ListForUpdate(ctx, "PayrollLeaveDay", map[string]any{"id": map[string]any{"$in": in}, "__skip_total": true}, int32(len(in)), 0)
	if err != nil {
		return err
	}
	if len(rows) != len(in) {
		return apperr.Conflict("unpaid leave of this run changed meanwhile; cancel this run and run payroll again")
	}
	for _, row := range rows {
		if mapString(row, "status") != leaveDayDeducted {
			return apperr.Conflict("unpaid leave of this run was refunded by another run meanwhile; cancel this run and run payroll again")
		}
		if _, err := crudPort.Update(ctx, "PayrollLeaveDay", mapString(row, "id"), map[string]any{
			"status": leaveDayRefunded, "refunded_in_run_id": runID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// leaveDaysLabel is a count of leave days as a payslip reads it: "1 day", "2.5 days".
func leaveDaysLabel(days float64) string {
	if days == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%g days", days)
}

// leaveAdjustmentLines are the payslip lines of an employee's unpaid leave.
func leaveAdjustmentLines(adj leaveAdjustment) []types.PayslipLineDTO {
	var lines []types.PayslipLineDTO
	if adj.currentAmount > 0 {
		lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave", Name: fmt.Sprintf("Unpaid leave (%s)", leaveDaysLabel(adj.currentDays)), Amount: adj.currentAmount})
	}
	if adj.lateAmount > 0 {
		lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave", Name: fmt.Sprintf("Unpaid leave of earlier periods (%s)", leaveDaysLabel(adj.lateDays)), Amount: adj.lateAmount})
	}
	if adj.takenBackAmount > 0 {
		lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave", Name: fmt.Sprintf("Cancelled paid leave (%s)", leaveDaysLabel(adj.takenBackDays)), Amount: adj.takenBackAmount})
	}
	if adj.refundAmount > 0 {
		lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave_refund", Name: fmt.Sprintf("Refund of cancelled unpaid leave (%g days)", adj.refundDays), Amount: adj.refundAmount, Taxable: true})
	}
	return lines
}

// leaveDeductsPay reads what the leave policy decided for a request when it
// was sent (raw_payload.deduct_pay); ok is false for a request without it.
func leaveDeductsPay(lr map[string]any) (deducts, ok bool) {
	payload, _ := conv.JSONObject(lr["raw_payload"])
	deducts, ok = payload["deduct_pay"].(bool)
	return deducts, ok
}
