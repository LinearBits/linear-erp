package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const schedulingRosterPolicyLogicKey = "scheduling.roster_policy"

// laborRulesFromPolicy evaluates scheduling.roster_policy to determine the
// company's baseline labor limits before any per-request RulesInput overrides.
func laborRulesFromPolicy(ctx context.Context, employeeRole, department, employmentType string, isNightShift bool) LaborRules {
	rules := DefaultLaborRules()
	r, ok := logicinvoke.ResolveOptional(ctx, schedulingRosterPolicyLogicKey, map[string]any{
		"employee_role":   strings.ToLower(strings.TrimSpace(employeeRole)),
		"department":      strings.ToLower(strings.TrimSpace(department)),
		"employment_type": strings.ToLower(strings.TrimSpace(employmentType)),
		"is_night_shift":  isNightShift,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return rules
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "min_rest_hours"); found && v >= 0 && v <= 24 {
		rules.MinRestHours = v
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "max_daily_hours"); found && v >= 0 && v <= 24 {
		rules.MaxDailyHours = v
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "max_weekly_hours"); found && v >= 0 && v <= 168 {
		rules.MaxWeeklyHours = v
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "max_consecutive_days"); found && v >= 0 && v <= 31 {
		rules.MaxConsecutiveDays = int(v)
	}
	return rules
}

type rosterPolicyCacheKey struct {
	role, dept, empType string
	night               bool
}

// rosterPolicyResolver memoizes per-employee scheduling.roster_policy lookups
// and applies validated per-request overrides on top of the resolved policy.
func rosterPolicyResolver(ctx context.Context, overrides *RulesInput) func(role, department, employmentType string, isNightShift bool) LaborRules {
	cache := map[rosterPolicyCacheKey]LaborRules{}
	return func(role, department, employmentType string, isNightShift bool) LaborRules {
		k := rosterPolicyCacheKey{
			role:    strings.ToLower(strings.TrimSpace(role)),
			dept:    strings.ToLower(strings.TrimSpace(department)),
			empType: strings.ToLower(strings.TrimSpace(employmentType)),
			night:   isNightShift,
		}
		if cached, ok := cache[k]; ok {
			return cached
		}
		base := laborRulesFromPolicy(ctx, k.role, k.dept, k.empType, k.night)
		resolved, err := overrides.resolveWithBase(base)
		if err != nil {
			resolved = base
		}
		cache[k] = resolved
		return resolved
	}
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

// employeeNames reads the company's employees by id. The list leaves out
// archived employees and carries the full name, job title, employment type,
// department, and employment status.
func employeeNames(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope) (map[string]person, map[string]string, error) {
	rows, err := listAll(ctx, port, "Employee", scope.filter(map[string]any{}))
	if err != nil {
		return nil, nil, err
	}
	deptNames := map[string]string{}
	depts, err := listAll(ctx, port, "Department", scope.filter(map[string]any{}))
	if err != nil {
		return nil, nil, err
	}
	for _, dept := range depts {
		if id := strings.TrimSpace(conv.AsString(dept["id"])); id != "" {
			if name := strings.TrimSpace(conv.AsString(dept["name"])); name != "" {
				deptNames[id] = name
			}
		}
	}
	out := make(map[string]person, len(rows))
	for _, row := range rows {
		id := conv.AsString(row["id"])
		if id == "" {
			continue
		}
		name := strings.TrimSpace(conv.AsString(row["full_name"]))
		if name == "" {
			name = strings.TrimSpace(strings.TrimSpace(conv.AsString(row["first_name"])) + " " + strings.TrimSpace(conv.AsString(row["last_name"])))
		}
		if name == "" {
			name = strings.TrimSpace(conv.AsString(row["employee_number"]))
		}
		_, ended := endedEmploymentStatuses[strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_status"])))]
		out[id] = person{
			name:           name,
			jobTitle:       strings.TrimSpace(conv.AsString(row["job_title"])),
			employmentType: strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_type"]))),
			department:     resolveDepartment(row, deptNames),
			schedulable:    !ended && !conv.ToBool(row["archived"]),
		}
	}
	return out, deptNames, nil
}
