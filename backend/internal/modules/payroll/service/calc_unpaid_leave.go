package service

import (
	"context"
	"fmt"
	"slices"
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
	// absent and late are what attendance takes off a salary (addMissedTime).
	absent map[string]map[time.Time]bool
	late   map[string]map[time.Time]int // minutes
	// from is the first day the requests were read from. A day before it, which
	// only a final run settled, is not known to be cancelled.
	from time.Time
}

type deductedLeaveDay struct {
	id     string
	amount float64
	reason string
}

// leaveAdjustment is a payslip's unpaid leave: the days it deducts (this
// period's and earlier days approved after their run) and the earlier
// deductions it refunds because their leave is no longer approved.
type leaveAdjustment struct {
	currentDays   float64
	currentAmount float64
	lateDays      float64
	lateAmount    float64
	refundAmount  float64
	deductions    []types.PayrollLeaveDayDTO
	// tardyAmount is what late clock-ins take off. Percentages of the base
	// pay do not shrink with it.
	tardyAmount     float64
	lines           []types.PayslipLineDTO // what was taken off and given back
	refundedLeaveID []string               // payroll_leave_days ids
	// Paid leave that was cancelled after hourly staff were paid for it.
	takenBackDays   float64
	takenBackAmount float64
	takenBackIDs    []string // payroll_paid_days ids
	// decimals of the payroll currency the amounts are rounded to.
	decimals int
}

func (a leaveAdjustment) deductedDays() float64 { return a.currentDays + a.lateDays + a.takenBackDays }

// laterAmount is what leave of earlier periods and late clock-ins take off this
// pay.
func (a leaveAdjustment) laterAmount() float64 {
	return money.Round(a.lateAmount+a.takenBackAmount+a.tardyAmount, a.decimals)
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
			reason := mapString(row, "reason")
			if reason == "" {
				reason = dayUnpaidLeave
			}
			out.deducted[emp][day] = deductedLeaveDay{id: mapString(row, "id"), amount: amount, reason: reason}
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
//   - earlier deductions that no longer hold (the leave is not approved any
//     more, attendance was corrected) are refunded at the amount deducted.
//
// A day marked absent costs what a day of unpaid leave does, and being late a
// part of it (latePay).
func unpaidLeaveAdjustment(emp map[string]any, periodBase float64, period payrollPeriod, inputs payrollInputs) (adj leaveAdjustment) {
	d := inputs.decimals
	adj.decimals = d
	id := mapString(emp, "id")
	approved, absent, tardy := inputs.unpaidLeave.approved[id], inputs.unpaidLeave.absent[id], inputs.unpaidLeave.late[id]
	deducted := inputs.unpaidLeave.deducted[id]
	costsDay := make(map[time.Time]string, len(approved)+len(absent))
	for day := range absent {
		costsDay[day] = dayAbsent
	}
	for day := range approved {
		costsDay[day] = dayUnpaidLeave
	}

	// done are the days earlier runs took off that still hold.
	done := map[time.Time]bool{}
	refunds := map[string]*daysTaken{}
	for _, day := range sortedDays(deducted) {
		was := deducted[day]
		if day.After(period.end) || day.Before(inputs.unpaidLeave.from) {
			done[day] = true
			continue
		}
		_, still := costsDay[day]
		if was.reason == dayLate {
			_, still = tardy[day]
		}
		if still {
			done[day] = true
			continue
		}
		if refunds[was.reason] == nil {
			refunds[was.reason] = &daysTaken{}
		}
		refunds[was.reason].add(was.amount, 0)
		adj.refundAmount += was.amount
		adj.refundedLeaveID = append(adj.refundedLeaveID, was.id)
	}
	adj.refundAmount = money.Round(adj.refundAmount, d)
	defer func() { adj.lines = append(adj.lines, refundLines(refunds, d)...) }()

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
	for _, day := range sortedDays(costsDay) {
		if done[day] || day.After(period.end) || !(rateOn(day) > 0) {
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
	take := func(day time.Time, r, limit float64) bool {
		if r != rate {
			earlier, n, rate = earlier+float64(n)*rate, 0, r
		}
		amount := money.Round(money.Round(earlier+float64(n+1)*rate, d)-money.Round(earlier+float64(n)*rate, d), d)
		if amount <= 0 || money.ToMinor(total+amount, d) > money.ToMinor(limit, d) {
			return false
		}
		n++
		total = money.Round(total+amount, d)
		adj.deductions = append(adj.deductions, types.PayrollLeaveDayDTO{
			EmployeeID: id, LeaveRequestID: approved[day], Day: day.Format(time.DateOnly), Amount: amount, Reason: costsDay[day],
		})
		return true
	}
	scale := wholeLeaveScale(current, workingDays(from, to, inputs.calendar), periodBase, rateOn, inputs.calendar)
	for _, day := range current {
		if !take(day, rateOn(day)*scale, periodBase) {
			break
		}
		adj.currentDays++
		adj.currentAmount = total
	}
	for _, day := range late {
		if !take(day, rateOn(day), periodBase+adj.refundAmount) {
			break
		}
		adj.lateDays++
	}
	adj.lateAmount = money.Round(total-adj.currentAmount, d)

	for _, day := range sortedDays(tardy) {
		if _, whole := costsDay[day]; whole || done[day] || day.After(period.end) || !employedOn(emp, day) {
			continue
		}
		amount := money.Round(latePay(rateOn(day), tardy[day], inputs.settings), d)
		if amount <= 0 {
			continue
		}
		if money.ToMinor(total+amount, d) > money.ToMinor(periodBase+adj.refundAmount, d) {
			break
		}
		total = money.Round(total+amount, d)
		adj.tardyAmount = money.Round(adj.tardyAmount+amount, d)
		adj.deductions = append(adj.deductions, types.PayrollLeaveDayDTO{
			EmployeeID: id, Day: day.Format(time.DateOnly), Amount: amount, Reason: dayLate, Minutes: tardy[day],
		})
	}
	adj.lines = deductionLines(adj.deductions, period.start, d)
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
	// Refunds first: a day given back for one reason can be taken for another.
	if err := refundLeaveDays(ctx, crudPort, runID, refunds); err != nil {
		return err
	}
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
			"reason":           d.Reason,
			"minutes":          nullIfZero(d.Minutes),
			"status":           leaveDayDeducted,
		}); err != nil {
			return fmt.Errorf("record the day %s taken off pay: %w", d.Day, err)
		}
	}
	return nil
}

func nullIfZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func refundLeaveDays(ctx context.Context, crudPort plugincaps.CRUDPort, runID string, refunds []string) error {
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

// daysTaken counts days of one reason and what they come to.
type daysTaken struct {
	days, minutes int
	amount        float64
}

func (t *daysTaken) add(amount float64, minutes int) {
	t.days++
	t.minutes += minutes
	t.amount += amount
}

func timesLabel(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// deductionLines are the payslip lines of the days a payslip takes off: per
// reason, this period's and the ones of earlier periods.
func deductionLines(days []types.PayrollLeaveDayDTO, periodStart time.Time, decimals int) []types.PayslipLineDTO {
	type group struct {
		reason  string
		earlier bool
	}
	sums := map[group]*daysTaken{}
	for _, d := range days {
		g := group{d.Reason, d.Day < periodStart.Format(time.DateOnly)}
		if sums[g] == nil {
			sums[g] = &daysTaken{}
		}
		sums[g].add(d.Amount, d.Minutes)
	}
	var lines []types.PayslipLineDTO
	for _, line := range []struct {
		group
		name string
	}{
		{group{dayUnpaidLeave, false}, "Unpaid leave"}, {group{dayUnpaidLeave, true}, "Unpaid leave of earlier periods"},
		{group{dayAbsent, false}, "Absent"}, {group{dayAbsent, true}, "Absent in earlier periods"},
		{group{dayLate, false}, "Late"}, {group{dayLate, true}, "Late in earlier periods"},
	} {
		sum := sums[line.group]
		if sum == nil {
			continue
		}
		detail := leaveDaysLabel(float64(sum.days))
		if line.reason == dayLate {
			detail = fmt.Sprintf("%s, %d min", timesLabel(sum.days), sum.minutes)
		}
		lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave", Name: fmt.Sprintf("%s (%s)", line.name, detail), Amount: money.Round(sum.amount, decimals)})
	}
	return lines
}

// refundLines are the payslip lines of deductions given back, per reason.
func refundLines(refunds map[string]*daysTaken, decimals int) []types.PayslipLineDTO {
	var lines []types.PayslipLineDTO
	for _, line := range []struct{ reason, name string }{
		{dayUnpaidLeave, "Refund of cancelled unpaid leave (%d days)"}, {dayAbsent, "Refund of corrected absence (%d days)"}, {dayLate, "Refund of corrected late days (%d)"},
	} {
		if sum := refunds[line.reason]; sum != nil {
			lines = append(lines, types.PayslipLineDTO{Type: "unpaid_leave_refund", Name: fmt.Sprintf(line.name, sum.days), Amount: money.Round(sum.amount, decimals), Taxable: true})
		}
	}
	return lines
}

// leaveAdjustmentLines are the payslip lines of the days taken off and given
// back.
func leaveAdjustmentLines(adj leaveAdjustment) []types.PayslipLineDTO {
	lines := slices.Clone(adj.lines)
	if adj.takenBackAmount > 0 {
		taken := types.PayslipLineDTO{Type: "unpaid_leave", Name: fmt.Sprintf("Cancelled paid leave (%s)", leaveDaysLabel(adj.takenBackDays)), Amount: adj.takenBackAmount}
		// Before what is given back.
		at := slices.IndexFunc(lines, func(l types.PayslipLineDTO) bool { return l.Type == "unpaid_leave_refund" })
		if at < 0 {
			at = len(lines)
		}
		lines = slices.Insert(lines, at, taken)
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
