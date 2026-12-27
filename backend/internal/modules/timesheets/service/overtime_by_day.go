package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// overtimeDecision is what the company's overtime rule decided about a
// timesheet being sent: what the timesheet keeps for payroll
// (raw_payload.overtime_policy, nil when no rule of its own decided), and
// whether its hours need an approver, and why.
type overtimeDecision struct {
	kept          map[string]any
	needsApproval bool
	reasons       []string
}

// decideOvertime asks the overtime rule about a timesheet: a rule of the
// company's own about each day of it, the built-in one about its total. The
// built-in one is an example to start from: what it says of rates and approval
// changes nobody's pay and asks nobody.
func (s *Service) decideOvertime(ctx context.Context, data map[string]any, entries []map[string]any) (overtimeDecision, error) {
	total := conv.ToFloat64(data["total_hours"])
	if total <= 0 {
		total = approvalHours(entries)
	}
	own, err := runner.Own(ctx, timesheetsOvertimePolicyLogicKey)
	if err != nil {
		return overtimeDecision{}, err
	}
	if own {
		return s.decideOvertimeByDay(ctx, data, entries, money.Round(total, 2))
	}
	sheet := maps.Clone(data)
	sheet["total_hours"] = total
	_, err = evaluateTimesheetOvertimePolicy(ctx, sheet)
	return overtimeDecision{}, err
}

// decideOvertimeByDay asks the company's rule about every day of a timesheet
// that has an entry: any day it does not allow refuses the timesheet, any day
// that needs approval sends it to an approver, and each day keeps its own limit
// and rate.
func (s *Service) decideOvertimeByDay(ctx context.Context, data map[string]any, entries []map[string]any, total float64) (overtimeDecision, error) {
	hours := hoursByDay(entries)
	days := slices.SortedFunc(maps.Keys(hours), time.Time.Compare)
	if len(days) == 0 {
		// Nothing is entered: the rule is asked about the first day.
		first, _ := entryDate(data["period_start"])
		days = append(days, first)
	}
	facts, err := s.weekFacts(ctx, data, entries, days)
	if err != nil {
		return overtimeDecision{}, err
	}
	var out overtimeDecision
	limits := map[string]any{}
	for _, day := range days {
		answer := askOvertimePolicy(ctx, map[string]any{
			"daily_hours":   hours[day],
			"weekly_hours":  total,
			"hours_in_week": money.Round(facts.hours[facts.calendar.WeekStart(day)], 2),
			"is_weekend":    facts.calendar.Weekend[day.Weekday()],
			"is_holiday":    facts.calendar.Holidays[day],
			"employee_role": strings.TrimSpace(tenant.FromContext(ctx).Role),
			"worker_role":   facts.workerRole,
		})
		if answer.refused {
			return overtimeDecision{}, logicinvoke.Refused(ctx, timesheetsOvertimePolicyLogicKey, apperr.Validation(
				fmt.Sprintf("the overtime rule does not allow the hours of %s%s: correct them, then send the timesheet again", day.Format(time.DateOnly), answer.because())))
		}
		if len(answer.limit) > 0 {
			limits[day.Format(time.DateOnly)] = answer.limit
		}
		if answer.requiresApproval {
			out.needsApproval = true
			if answer.reason != "" && !slices.Contains(out.reasons, answer.reason) {
				out.reasons = append(out.reasons, answer.reason)
			}
		}
	}
	if len(limits) > 0 {
		out.kept = map[string]any{"days": limits, "requires_approval": out.needsApproval}
	}
	return out, nil
}

// weekFacts are what a rule is told about a day besides its hours.
type weekFacts struct {
	calendar   plugincaps.WorkCalendar
	hours      map[time.Time]float64 // by the first day of the week
	workerRole string
}

// weekFacts reads the company's days off, the hours of the weeks the days are
// in (a week can begin or end on the timesheet before or after this one) and
// the role of the employee.
func (s *Service) weekFacts(ctx context.Context, data map[string]any, entries []map[string]any, days []time.Time) (weekFacts, error) {
	out := weekFacts{hours: map[time.Time]float64{}}
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	var err error
	if out.workerRole, err = s.workerRole(ctx, employeeID); err != nil {
		return out, err
	}
	scope := tenant.FromContext(ctx)
	calendar, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.HRCalendarCapability)
	if err != nil {
		return out, err
	}
	if ok {
		if out.calendar, err = calendar.CompanyWorkCalendar(ctx, scope.TenantID, scope.CompanyID, days[0], days[len(days)-1]); err != nil {
			return out, fmt.Errorf("company work calendar: %w", err)
		}
	}
	from, to := out.calendar.WeekStart(days[0]), out.calendar.WeekStart(days[len(days)-1]).AddDate(0, 0, 6)
	around, err := s.entriesAround(ctx, conv.AsString(data["id"]), employeeID, from, to)
	if err != nil {
		return out, err
	}
	for day, hours := range hoursByDay(slices.Concat(entries, around)) {
		out.hours[out.calendar.WeekStart(day)] += hours
	}
	return out, nil
}

// entriesAround are the entries of an employee in [from, to] on their other
// timesheets.
func (s *Service) entriesAround(ctx context.Context, timesheetID, employeeID string, from, to time.Time) ([]map[string]any, error) {
	if employeeID == "" {
		return nil, nil
	}
	sheets, err := s.deps.CRUD.ListData(ctx, "Timesheet", map[string]any{
		"employee_id": employeeID, "company_id": tenant.FromContext(ctx).CompanyID,
		"period_start": map[string]any{"$lte": to.Format(time.DateOnly)}, "period_end": map[string]any{"$gte": from.Format(time.DateOnly)},
		"__skip_total": true,
	}, maxTimesheetEntries, 0)
	if err != nil {
		return nil, err
	}
	var others []any
	for _, sheet := range sheets {
		if id := conv.AsString(sheet["id"]); id != timesheetID && conv.AsString(sheet["status"]) != "archived" && entryCounts(sheet) {
			others = append(others, id)
		}
	}
	if len(others) == 0 {
		return nil, nil
	}
	return s.deps.CRUD.ListData(ctx, "TimesheetEntry", map[string]any{
		"timesheet_id": map[string]any{"$in": others},
		"work_date":    map[string]any{"$gte": from.Format(time.DateOnly), "$lte": to.Format(time.DateOnly)},
		"__skip_total": true,
	}, maxTimesheetEntries, 0)
}

// workerRole is the role of the employee a timesheet belongs to: the strongest
// one their account has in this company, else the one on their record.
func (s *Service) workerRole(ctx context.Context, employeeID string) (string, error) {
	if employeeID == "" {
		return "", nil
	}
	employee, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	if userID := strings.TrimSpace(conv.AsString(employee["user_id"])); userID != "" {
		users, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.UserLookupCapability)
		if err != nil {
			return "", err
		}
		if ok {
			roles, err := users.GetRolesForCompany(ctx, userID, tenant.FromContext(ctx).CompanyID)
			if err != nil {
				return "", fmt.Errorf("role of the employee: %w", err)
			}
			if len(roles) > 0 {
				return roles[0].RoleType, nil
			}
		}
	}
	return strings.TrimSpace(conv.AsString(employee["pos_role"])), nil
}
