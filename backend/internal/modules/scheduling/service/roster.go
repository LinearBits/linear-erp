package service

import (
	"context"
	"sort"
	"time"


	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// rosterMargin is how far around a schedule (or a shift to cover) other
// shifts are read, so rest, the week's hours and a run of days are judged
// across the schedule's edges: a full week either side, or longer when the
// run of days allowed is longer than that (a run that began ten days before
// the schedule cannot be counted from seven days of it).
func rosterMargin(rules LaborRules) time.Duration {
	return time.Duration(max(7, rules.MaxConsecutiveDays+1)) * 24 * time.Hour
}

// titleLookups is how many employees' records are read at once for their job
// titles.
const titleLookups = 8

// rosterScope is the company a roster is read in: the schedule's own. A
// caller with no company selected still reads one company's people, not the
// tenant's.
type rosterScope struct{ tenantID, companyID string }

func scopeOf(schedule map[string]any) rosterScope {
	return rosterScope{tenantID: conv.AsString(schedule["tenant_id"]), companyID: conv.AsString(schedule["company_id"])}
}

func (s rosterScope) filter(filters map[string]any) map[string]any {
	filters["tenant_id"] = s.tenantID
	filters["company_id"] = s.companyID
	return filters
}

// rosterAccess checks what the caller may see of a whole roster. A role
// limited to its own records is refused: both functions lay out everybody's
// shifts. leave says whether the caller may read other people's leave: a
// grant on leave requests themselves, HR editing (employee:edit) or deciding
// leave (leaverequest:approve), as the generic leave list requires. The
// staff directory grant (employee:view) is not enough. Without it leave is
// not read and nobody's absence is disclosed.
func (s *Service) rosterAccess(ctx context.Context) (leave bool, err error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if plugincaps.SeesPartOfCompany(ctx, authz, "shift") {
		return false, apperr.Forbidden("the roster is not available to roles limited to part of the company's records")
	}
	quiet := plugincaps.WithSilentPermissionCheck(ctx)
	return authz.CheckPermission(quiet, "leaverequest", plugincaps.ActionView) == nil ||
		authz.CheckPermission(quiet, "employee", plugincaps.ActionEdit) == nil ||
		authz.CheckPermission(quiet, "leaverequest", plugincaps.ActionApprove) == nil, nil
}

const (
	defaultCoverLimit = 25
	maxCoverLimit     = 100
)

// RulesInput overrides the labor rules for one call. A field left out keeps
// its default; 0 turns the rule off.
type RulesInput struct {
	MinRestHours       *float64 `json:"min_rest_hours"`
	MaxDailyHours      *float64 `json:"max_daily_hours"`
	MaxWeeklyHours     *float64 `json:"max_weekly_hours"`
	MaxConsecutiveDays *int     `json:"max_consecutive_days"`
}

func (in *RulesInput) resolve() (LaborRules, error) {
	return in.resolveWithBase(DefaultLaborRules())
}

func (in *RulesInput) resolveWithBase(rules LaborRules) (LaborRules, error) {
	if in == nil {
		return rules, nil
	}
	limit := func(name string, v *float64, max float64, into *float64) error {
		if v == nil {
			return nil
		}
		if *v < 0 || *v > max {
			return apperr.Validation(name + " must be from 0 to " + trimHours(max))
		}
		*into = *v
		return nil
	}
	if err := limit("min_rest_hours", in.MinRestHours, 24, &rules.MinRestHours); err != nil {
		return rules, err
	}
	if err := limit("max_daily_hours", in.MaxDailyHours, 24, &rules.MaxDailyHours); err != nil {
		return rules, err
	}
	if err := limit("max_weekly_hours", in.MaxWeeklyHours, 168, &rules.MaxWeeklyHours); err != nil {
		return rules, err
	}
	if in.MaxConsecutiveDays != nil {
		if *in.MaxConsecutiveDays < 0 || *in.MaxConsecutiveDays > 31 {
			return rules, apperr.Validation("max_consecutive_days must be from 0 to 31")
		}
		rules.MaxConsecutiveDays = *in.MaxConsecutiveDays
	}
	return rules, nil
}

// RosterCheckRequest is the payload of checkSchedule.
type RosterCheckRequest struct {
	ID    string      `json:"id"`
	Rules *RulesInput `json:"rules"`
}

// EmployeeLoad is what one employee carries in a schedule.
type EmployeeLoad struct {
	EmployeeID string  `json:"employee_id"`
	Name       string  `json:"name"`
	Shifts     int     `json:"shifts"`
	Hours      float64 `json:"hours"`
	Breaches   int     `json:"breaches"`
}

// RosterCheck is a schedule held against the labor rules.
type RosterCheck struct {
	Schedule map[string]any `json:"schedule"`
	Rules    LaborRules     `json:"rules"`
	// Violations are the breaches that involve a shift of this schedule,
	// ordered by employee and day. A breach may also name a shift of a
	// neighbouring schedule (the late shift before an early one).
	Violations []Violation `json:"violations"`
	// Employees are the people rostered, most breaches first.
	Employees []EmployeeLoad `json:"employees"`
	Shifts    int            `json:"shifts"`
	Hours     float64        `json:"hours"`
	// LeaveChecked is false when the caller may not read leave requests: a
	// shift on a day of approved leave is then not reported.
	LeaveChecked bool `json:"leave_checked"`
}

// CheckSchedule holds a schedule's live shifts against the labor rules. Each
// employee's other live shifts around the schedule count too (see
// rosterMargin), so a breach across the schedule's edge is found; approved
// leave comes from HR, for a caller who may read it.
func (s *Service) CheckSchedule(ctx context.Context, req RosterCheckRequest) (*RosterCheck, error) {
	baseRules := laborRulesFromPolicy(ctx, "", "", "", false)
	rules, err := req.Rules.resolveWithBase(baseRules)
	if err != nil {
		return nil, err
	}
	leaveVisible, err := s.rosterAccess(ctx)
	if err != nil {
		return nil, err
	}
	port, err := s.port(ctx)
	if err != nil {
		return nil, err
	}
	schedule, err := s.scheduleInCompany(ctx, port, req.ID)
	if err != nil {
		return nil, err
	}
	period, err := periodOf(schedule)
	if err != nil {
		return nil, err
	}
	scheduleID := conv.AsString(schedule["id"])
	scope, margin := scopeOf(schedule), rosterMargin(rules)
	shifts, err := liveShiftsBetween(ctx, port, scope, "", period.start.Add(-margin), period.end.Add(margin))
	if err != nil {
		return nil, err
	}
	rostered := map[string]bool{}
	own := map[string]bool{}
	loads := map[string]*EmployeeLoad{}
	empShifts := map[string][]WorkShift{}
	out := &RosterCheck{
		Schedule: schedule, Rules: rules, Violations: []Violation{}, Employees: []EmployeeLoad{}, LeaveChecked: leaveVisible,
	}
	for _, shift := range shifts {
		empShifts[shift.EmployeeID] = append(empShifts[shift.EmployeeID], shift)
		if shift.ScheduleID != scheduleID {
			continue
		}
		rostered[shift.EmployeeID] = true
		own[shift.ID] = true
		load := loads[shift.EmployeeID]
		if load == nil {
			load = &EmployeeLoad{EmployeeID: shift.EmployeeID}
			loads[shift.EmployeeID] = load
		}
		load.Shifts++
		load.Hours += shift.End.Sub(shift.Start).Hours()
		out.Shifts++
		out.Hours += shift.End.Sub(shift.Start).Hours()
	}
	if len(rostered) == 0 {
		return out, nil
	}
	names, deptNames, err := employeeNames(ctx, port, scope)
	if err != nil {
		return nil, err
	}
	scheduleDept := resolveDepartment(schedule, deptNames)
	resolvePolicy := rosterPolicyResolver(ctx, req.Rules)
	empRulesByID := make(map[string]LaborRules, len(rostered))
	maxMargin := margin
	for empID := range rostered {
		empRules := resolvePolicy(policyInputs(names[empID], empShifts[empID], scheduleID, scheduleDept, period.loc))
		empRulesByID[empID] = empRules
		if m := rosterMargin(empRules); m > maxMargin {
			maxMargin = m
		}
	}
	if maxMargin > margin {
		if shifts, err = liveShiftsBetween(ctx, port, scope, "", period.start.Add(-maxMargin), period.end.Add(maxMargin)); err != nil {
			return nil, err
		}
		for empID := range rostered {
			empOwn := empShifts[empID][:0]
			for _, shift := range shifts {
				if shift.EmployeeID == empID {
					empOwn = append(empOwn, shift)
				}
			}
			empRulesByID[empID] = resolvePolicy(policyInputs(names[empID], empOwn, scheduleID, scheduleDept, period.loc))
		}
		margin = maxMargin
	}
	relevant := shifts[:0:0]
	for _, shift := range shifts {
		if rostered[shift.EmployeeID] {
			relevant = append(relevant, shift)
		}
	}
	var leaves []LeaveSpan
	if leaveVisible {
		if leaves, err = approvedLeaveBetween(ctx, port, scope, period.start.Add(-margin), period.end.Add(margin), period.loc); err != nil {
			return nil, err
		}
	}
	for _, v := range CheckRosterWithRules(relevant, leaves, func(empID string, _ []WorkShift) LaborRules {
		if er, ok := empRulesByID[empID]; ok {
			return er
		}
		return rules
	}, period.loc) {
		for i := len(v.ShiftIDs) - 1; i >= 0; i-- {
			if own[v.ShiftIDs[i]] {
				v.CoverShiftID = v.ShiftIDs[i]
				break
			}
		}
		if v.CoverShiftID == "" {
			continue
		}
		out.Violations = append(out.Violations, v)
		loads[v.EmployeeID].Breaches++
	}
	for _, load := range loads {
		load.Hours = roundHours(load.Hours)
		load.Name = names[load.EmployeeID].name
		out.Employees = append(out.Employees, *load)
	}
	sort.Slice(out.Employees, func(i, j int) bool {
		a, b := out.Employees[i], out.Employees[j]
		if a.Breaches != b.Breaches {
			return a.Breaches > b.Breaches
		}
		if a.Hours != b.Hours {
			return a.Hours > b.Hours
		}
		return a.EmployeeID < b.EmployeeID
	})
	out.Hours = roundHours(out.Hours)
	return out, nil
}

// CoverRequest is the payload of findShiftCover: an existing shift to hand to
// someone else (shift_id), or a new one to fill (schedule_id with its times).
type CoverRequest struct {
	ShiftID    string      `json:"shift_id"`
	ScheduleID string      `json:"schedule_id"`
	ShiftStart string      `json:"shift_start"`
	ShiftEnd   string      `json:"shift_end"`
	Role       string      `json:"role"`
	Rules      *RulesInput `json:"rules"`
	Limit      int         `json:"limit"`
}

// NamedCandidate is a cover candidate with the employee's name.
type NamedCandidate struct {
	CoverCandidate
	Name     string `json:"name"`
	JobTitle string `json:"job_title"`
}

// ShiftCover ranks who could take a shift.
type ShiftCover struct {
	ShiftStart string     `json:"shift_start"`
	ShiftEnd   string     `json:"shift_end"`
	Role       string     `json:"role"`
	Rules      LaborRules `json:"rules"`
	// Candidates are the best first, cut to the limit.
	Candidates []NamedCandidate `json:"candidates"`
	// Eligible is how many employees could take the shift without breaking a
	// rule, and Considered how many were weighed.
	Eligible   int `json:"eligible"`
	Considered int `json:"considered"`
	// LeaveChecked is false when the caller may not read leave requests:
	// someone on approved leave may then be listed as free.
	LeaveChecked bool `json:"leave_checked"`
}

// FindShiftCover ranks the company's employees for a shift: the ones who are
// free, not on leave and stay within the labor rules first, the least loaded
