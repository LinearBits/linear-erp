package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Why a day costs a salary (payroll_leave_days.reason).
const (
	dayUnpaidLeave = "leave"
	dayAbsent      = "absence"
	dayLate        = "late"
)

// missedDay is what attendance says about a day somebody was not there in
// full: marked absent, or marked late and by how many minutes (0 when the
// start of the day is not known, or changed since).
type missedDay struct {
	absent, late bool
	minutes      int
}

// missedTimeSQL reads the days marked absent and the first clock-in of the days
// marked late, with when the employee's published shift of the day began.
// Somebody marked absent for one shift who worked another that day is not
// absent.
const missedTimeSQL = `
SELECT a.employee_id, a.work_date, bool_and(a.status = 'absent'),
	min(a.clock_in) FILTER (WHERE a.status <> 'absent'),
	COALESCE((array_agg(a.status ORDER BY a.clock_in) FILTER (WHERE a.clock_in IS NOT NULL))[1] = 'late', false),
	(SELECT min(s.shift_start) FROM shifts s
	 WHERE s.tenant_id = a.tenant_id AND s.company_id = a.company_id AND s.employee_id = a.employee_id
		AND s.status = 'published' AND s.deleted_at IS NULL AND NOT COALESCE(s.archived, false) AND NOT COALESCE(s.voided, false)
		AND (s.shift_start AT TIME ZONE $5)::date = a.work_date)
FROM attendance a
WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND a.work_date BETWEEN $3 AND $4 AND NOT a.archived AND a.deleted_at IS NULL
GROUP BY a.tenant_id, a.company_id, a.employee_id, a.work_date
HAVING bool_and(a.status = 'absent') OR bool_or(a.status = 'late')`

// loadMissedTime reads the days in [from, to] each employee was marked absent
// or came late.
func loadMissedTime(ctx context.Context, pool db.Pool, crudPort plugincaps.CRUDPort, tenantID, companyID string, from, to time.Time, settings hrsettings.Settings) (map[string]map[time.Time]missedDay, error) {
	if pool == nil {
		return nil, nil
	}
	loc := companyday.Location(ctx, crudPort, companyID)
	rows, err := db.Querier(ctx, pool).Query(ctx, missedTimeSQL, tenantID, companyID, from, to, loc.String())
	if err != nil {
		return nil, fmt.Errorf("list absences: %w", err)
	}
	defer rows.Close()
	out := map[string]map[time.Time]missedDay{}
	for rows.Next() {
		var employee string
		var day time.Time
		var missed missedDay
		var in, shift *time.Time
		if err := rows.Scan(&employee, &day, &missed.absent, &in, &missed.late, &shift); err != nil {
			return nil, fmt.Errorf("list absences: %w", err)
		}
		if !missed.absent && !missed.late {
			continue
		}
		day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		if missed.late {
			missed.minutes = minutesLate(day, *in, shift, loc, settings)
		}
		if out[employee] == nil {
			out[employee] = map[time.Time]missedDay{}
		}
		out[employee][day] = missed
	}
	return out, rows.Err()
}

// minutesLate is how long after the start of their day somebody clocked in: the
// start of their shift, else the company's working day. Within the grace
// minutes nobody is late.
func minutesLate(day, in time.Time, shift *time.Time, loc *time.Location, settings hrsettings.Settings) int {
	grace := time.Duration(settings.LateGraceMinutes) * time.Minute
	limit, set := settings.LateAfter(day, loc)
	start := limit.Add(-grace)
	if shift != nil {
		start, set = *shift, true
	}
	if !set || !in.After(start.Add(grace)) {
		return 0
	}
	return int(in.Sub(start) / time.Minute)
}

// addMissedTime adds the absences and late clock-ins of working days that cost
// a salary. A day on approved leave is the leave's. A day an earlier run took
// off stays taken off, at what it cost then, for as long as attendance says the
// same: also once the setting is turned off or the working day starts at
// another time.
func (l *approvedLeave) addMissedTime(missed map[string]map[time.Time]missedDay, settings hrsettings.Settings, cal workCalendar) {
	l.absent, l.late = map[string]map[time.Time]bool{}, map[string]map[time.Time]int{}
	for emp, days := range missed {
		for day, m := range days {
			_, unpaid := l.approved[emp][day]
			_, paid := l.paid[emp][day]
			if unpaid || paid || !cal.IsWorkingDay(day) {
				continue
			}
			before := l.deducted[emp][day].reason
			if m.absent && (settings.DeductsAbsence(day) || before == dayAbsent) {
				if l.absent[emp] == nil {
					l.absent[emp] = map[time.Time]bool{}
				}
				l.absent[emp][day] = true
			}
			if m.late && ((m.minutes > 0 && settings.DeductsLate(day)) || before == dayLate) {
				if l.late[emp] == nil {
					l.late[emp] = map[time.Time]int{}
				}
				l.late[emp][day] = m.minutes
			}
		}
	}
}

// attendanceCounts reports whether attendance can change pay: a setting is on by
// the end of the period, or a day an earlier run took off may no longer hold.
func (l *approvedLeave) attendanceCounts(settings hrsettings.Settings, to time.Time) bool {
	if settings.DeductsAbsence(to) || settings.DeductsLate(to) {
		return true
	}
	for _, days := range l.deducted {
		for day, d := range days {
			if d.reason != dayUnpaidLeave && !day.Before(l.from) {
				return true
			}
		}
	}
	return false
}

// latePay is what being late costs of a day's pay: the minutes missed, or the
// percent of the step they reach.
func latePay(dayPay float64, minutes int, settings hrsettings.Settings) float64 {
	if len(settings.LateDeductionSteps) == 0 {
		return math.Min(dayPay, dayPay*float64(minutes)/(settings.StandardDailyHours*60))
	}
	percent := 0.0
	for _, step := range settings.LateDeductionSteps {
		if float64(minutes) >= step.FromMinutes {
			percent = step.DayPercent
		}
	}
	return dayPay * percent / 100
}

// wholeLeaveScale brings the price of a day to where the days off cost all of
// the period's pay, when somebody was off on every one of its working days: a
// day is priced on the company's basis, which need not add up to it. 1 when
// they worked, or were paid, on any day.
func wholeLeaveScale(off []time.Time, working int, pay float64, rateOn func(time.Time) float64, cal workCalendar) float64 {
	var days int
	var cost float64
	for _, day := range off {
		cost += rateOn(day)
		if cal.IsWorkingDay(day) {
			days++
		}
	}
	if days == 0 || days < working || !(cost > 0) {
		return 1
	}
	return pay / cost
}
