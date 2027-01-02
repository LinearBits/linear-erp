package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const schedulingRosterPolicyLogicKey = "scheduling.roster_policy"

// rosterPolicyAnswer is what scheduling.roster_policy answers for one kind of
// employee.
type rosterPolicyAnswer struct {
	// rules are the limits the roster check measures against: the built-in one
	// wherever the rule names none.
	rules LaborRules
	// own: the company wrote the rule. binding holds the limits it states, past
	// which no shift is saved or published; a zero one is not checked.
	own     bool
	binding LaborRules
}

// rosterPolicy asks scheduling.roster_policy for the limits of one kind of
// employee, before any per-request RulesInput overrides.
func rosterPolicy(ctx context.Context, employeeRole, department, employmentType string, isNightShift bool) rosterPolicyAnswer {
	answer := rosterPolicyAnswer{rules: DefaultLaborRules()}
	r, ok := logicinvoke.ResolveOptional(ctx, schedulingRosterPolicyLogicKey, map[string]any{
		"employee_role":   strings.ToLower(strings.TrimSpace(employeeRole)),
		"department":      strings.ToLower(strings.TrimSpace(department)),
		"employment_type": strings.ToLower(strings.TrimSpace(employmentType)),
		"is_night_shift":  isNightShift,
	})
	answer.own = ok && r.Source.Own()
	if !ok || r.Error != "" || !r.UsedLogic {
		return answer
	}
	limit := func(field string, most float64, set func(*LaborRules, float64)) {
		v, found := logicinvoke.FloatOutput(r.Output, field)
		if !found || v < 0 || v > most {
			return
		}
		set(&answer.rules, v)
		if answer.own {
			set(&answer.binding, v)
		}
	}
	limit("min_rest_hours", 24, func(l *LaborRules, v float64) { l.MinRestHours = v })
	limit("max_daily_hours", 24, func(l *LaborRules, v float64) { l.MaxDailyHours = v })
	limit("max_weekly_hours", 168, func(l *LaborRules, v float64) { l.MaxWeeklyHours = v })
	limit("max_consecutive_days", 31, func(l *LaborRules, v float64) { l.MaxConsecutiveDays = int(v) })
	return answer
}

// laborRulesFromPolicy are the limits the roster check starts from.
func laborRulesFromPolicy(ctx context.Context, employeeRole, department, employmentType string, isNightShift bool) LaborRules {
	return rosterPolicy(ctx, employeeRole, department, employmentType, isNightShift).rules
}

type rosterPolicyCacheKey struct {
	role, dept, empType string
	night               bool
}

// rosterPolicies memoizes scheduling.roster_policy per kind of employee.
func rosterPolicies(ctx context.Context) func(role, department, employmentType string, isNightShift bool) rosterPolicyAnswer {
	cache := map[rosterPolicyCacheKey]rosterPolicyAnswer{}
	return func(role, department, employmentType string, isNightShift bool) rosterPolicyAnswer {
		k := rosterPolicyCacheKey{
			role:    strings.ToLower(strings.TrimSpace(role)),
			dept:    strings.ToLower(strings.TrimSpace(department)),
			empType: strings.ToLower(strings.TrimSpace(employmentType)),
			night:   isNightShift,
		}
		answer, ok := cache[k]
		if !ok {
			answer = rosterPolicy(ctx, k.role, k.dept, k.empType, k.night)
			cache[k] = answer
		}
		return answer
	}
}

// rosterPolicyResolver applies validated per-request overrides on top of each
// employee's scheduling.roster_policy.
func rosterPolicyResolver(ctx context.Context, overrides *RulesInput) func(role, department, employmentType string, isNightShift bool) LaborRules {
	policies := rosterPolicies(ctx)
	return func(role, department, employmentType string, isNightShift bool) LaborRules {
		base := policies(role, department, employmentType, isNightShift).rules
		resolved, err := overrides.resolveWithBase(base)
		if err != nil {
			return base
		}
		return resolved
	}
}

// policyInputs are what scheduling.roster_policy is asked about an employee
// holding shifts: the role they are rostered in, their department, how they
// are employed, and whether any of the shifts is at night.
func policyInputs(p person, shifts []WorkShift, scheduleID, scheduleDept string, loc *time.Location) (role, department, employmentType string, isNightShift bool) {
	return firstNonEmpty(primaryShiftRole(shifts, scheduleID), p.jobTitle),
		firstNonEmpty(p.department, scheduleDept), p.employmentType, hasNightShift(shifts, loc)
}

// shiftIsNight reports whether at least three hours of [start, end) fall inside
// local night hours [22:00, 06:00).
func shiftIsNight(start, end time.Time, loc *time.Location) bool {
	if !end.After(start) {
		return false
	}
	if loc == nil {
		loc = time.UTC
	}
	firstDay := workDay(start.Add(-6*time.Hour), loc)
	lastDay := workDay(end.Add(-time.Nanosecond), loc)
	var overlap time.Duration
	for d := firstDay; !d.After(lastDay); d = d.AddDate(0, 0, 1) {
		winStart := time.Date(d.Year(), d.Month(), d.Day(), 22, 0, 0, 0, loc)
		winEnd := time.Date(d.Year(), d.Month(), d.Day()+1, 6, 0, 0, 0, loc)
		lo := start
		if winStart.After(lo) {
			lo = winStart
		}
		hi := end
		if winEnd.Before(hi) {
			hi = winEnd
		}
		if hi.After(lo) {
			overlap += hi.Sub(lo)
		}
	}
	return overlap >= 3*time.Hour
}

func hasNightShift(shifts []WorkShift, loc *time.Location) bool {
	for _, s := range shifts {
		if shiftIsNight(s.Start, s.End, loc) {
			return true
		}
	}
	return false
}

func primaryShiftRole(shifts []WorkShift, scheduleID string) string {
	for _, s := range shifts {
		if s.ScheduleID == scheduleID && strings.TrimSpace(s.Role) != "" {
			return strings.TrimSpace(s.Role)
		}
	}
	for _, s := range shifts {
		if strings.TrimSpace(s.Role) != "" {
			return strings.TrimSpace(s.Role)
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type person struct {
	name, jobTitle, employmentType, department string
	// schedulable: still employed and not archived.
	schedulable bool
	lastDay     *time.Time
}

func (p person) canWorkAt(start time.Time, loc *time.Location) bool {
	if !p.schedulable {
		return false
	}
	if p.lastDay == nil {
		return true
	}
	return start.Before(localDayStart(p.lastDay.AddDate(0, 0, 1), loc))
}

func resolveDepartment(row map[string]any, deptNames map[string]string) string {
	if row == nil {
		return ""
	}
	if name := firstNonEmpty(conv.AsString(row["department"]), conv.AsString(row["department_name"])); name != "" {
		return name
	}
	deptID := strings.TrimSpace(conv.AsString(row["department_id"]))
	if deptID == "" {
		return ""
	}
	if name := strings.TrimSpace(deptNames[deptID]); name != "" {
		return name
	}
	return deptID
}

// departmentNames are the company's departments by id; none when they cannot
// be read.
func departmentNames(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope) map[string]string {
	names, err := loadDepartmentNames(ctx, port, scope)
	if err != nil {
		return map[string]string{}
	}
	return names
}

// loadDepartmentNames reads the company's departments by id.
func loadDepartmentNames(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope) (map[string]string, error) {
	names := map[string]string{}
	rows, err := listAll(ctx, port, "Department", scope.filter(map[string]any{}))
	if err != nil {
		return nil, err
	}
	for _, dept := range rows {
		if id := strings.TrimSpace(conv.AsString(dept["id"])); id != "" {
			if name := strings.TrimSpace(conv.AsString(dept["name"])); name != "" {
				names[id] = name
			}
		}
	}
	return names, nil
}

func personOf(row map[string]any, deptNames map[string]string) person {
	name := strings.TrimSpace(conv.AsString(row["full_name"]))
	if name == "" {
		name = strings.TrimSpace(strings.TrimSpace(conv.AsString(row["first_name"])) + " " + strings.TrimSpace(conv.AsString(row["last_name"])))
	}
	if name == "" {
		name = strings.TrimSpace(conv.AsString(row["employee_number"]))
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_status"])))
	leaving := strings.ToLower(strings.TrimSpace(conv.AsString(row["leaving_status"])))
	_, ended := endedEmploymentStatuses[status]
	_, leavingEnded := endedEmploymentStatuses[leaving]
	schedulable := !conv.ToBool(row["archived"]) && status != "inactive" && leaving != "inactive"
	var lastDay *time.Time
	if ended || leavingEnded {
		if d, err := entityplugin.ParseDateOnly(row["termination_date"], "termination_date"); err == nil {
			lastDay = &d
		} else {
			schedulable = false
		}
	}
	return person{
		name:           name,
		jobTitle:       strings.TrimSpace(conv.AsString(row["job_title"])),
		employmentType: strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_type"]))),
		department:     resolveDepartment(row, deptNames),
		schedulable:    schedulable,
		lastDay:        lastDay,
	}
}

// employeeNames reads the company's employees by id. The list leaves out
// archived employees and carries the full name, job title, employment type,
// department, and employment status.
func employeeNames(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope) (map[string]person, map[string]string, error) {
	rows, err := listAll(ctx, port, "Employee", scope.filter(map[string]any{
		"__fields": []string{
			"id", "tenant_id", "company_id", "full_name", "first_name", "last_name",
			"employee_number", "department_id", "job_title", "employment_type",
			"employment_status", "leaving_status", "termination_date", "archived",
		},
	}))
	if err != nil {
		return nil, nil, err
	}
	deptNames, err := loadDepartmentNames(ctx, port, scope)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[string]person, len(rows))
	for _, row := range rows {
		if id := conv.AsString(row["id"]); id != "" {
			out[id] = personOf(row, deptNames)
		}
	}
	return out, deptNames, nil
}
