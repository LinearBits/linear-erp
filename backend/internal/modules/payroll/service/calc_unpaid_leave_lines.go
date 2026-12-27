package service

import (
	"fmt"
	"slices"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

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
