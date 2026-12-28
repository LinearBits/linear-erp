package service

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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
// that week ahead (see RankCover). For an existing shift its current holder
// is left out, and the shift itself does not count against anyone.
func (s *Service) FindShiftCover(ctx context.Context, req CoverRequest) (*ShiftCover, error) {
	if _, err := req.Rules.resolve(); err != nil {
		return nil, err
	}
	if req.Limit < 0 || req.Limit > maxCoverLimit {
		return nil, apperr.Validation("limit must be from 1 to 100")
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultCoverLimit
	}
	leaveVisible, err := s.rosterAccess(ctx)
	if err != nil {
		return nil, err
	}
	port, err := s.port(ctx)
	if err != nil {
		return nil, err
	}

	slot := CoverSlot{Role: strings.TrimSpace(req.Role)}
	scheduleID := strings.TrimSpace(req.ScheduleID)
	shiftID := strings.TrimSpace(req.ShiftID)
	holder := ""
	if shiftID != "" {
		shift, err := getShift(ctx, port, shiftID)
		if err != nil {
			return nil, err
		}
		if statusOf(shift) == schedulingtypes.StatusCancelled {
			return nil, apperr.Conflict("a cancelled shift needs no cover")
		}
		if slot.Start, slot.End, err = shiftWindow(shift); err != nil {
			return nil, err
		}
		if slot.Role == "" {
			slot.Role = strings.TrimSpace(conv.AsString(shift["role"]))
		}
		scheduleID = conv.AsString(shift["schedule_id"])
		holder = conv.AsString(shift["employee_id"])
	} else {
		if slot.Start, slot.End, err = shiftWindow(map[string]any{"shift_start": req.ShiftStart, "shift_end": req.ShiftEnd}); err != nil {
			return nil, err
		}
	}
	schedule, err := s.scheduleInCompany(ctx, port, scheduleID)
	if err != nil {
		return nil, err
	}
	period, err := periodOf(schedule)
	if err != nil {
		return nil, err
	}
	if shiftID == "" && !period.contains(slot.Start) {
		return nil, apperr.Validation("the shift must start between the schedule's start_date and end_date (" +
			conv.AsString(schedule["timezone"]) + ")")
	}

	scope := scopeOf(schedule)
	people, deptNames, err := employeeNames(ctx, port, scope)
	if err != nil {
		return nil, err
	}
	resolvePolicy := rosterPolicyResolver(ctx, req.Rules)
	slotNight := shiftIsNight(slot.Start, slot.End, period.loc)
	slotDept := resolveDepartment(schedule, deptNames)
	rules := resolvePolicy(slot.Role, slotDept, "", slotNight)
	margin := rosterMargin(rules)
	candidates := make([]string, 0, len(people))
	for id, person := range people {
		if person.schedulable && id != holder {
			candidates = append(candidates, id)
			candRules := resolvePolicy(firstNonEmpty(slot.Role, person.jobTitle), firstNonEmpty(person.department, slotDept), person.employmentType, slotNight)
			if m := rosterMargin(candRules); m > margin {
				margin = m
			}
		}
	}
	sort.Strings(candidates)
	shifts, err := liveShiftsBetween(ctx, port, scope, "", slot.Start.Add(-margin), slot.End.Add(margin))
	if err != nil {
		return nil, err
	}
	others := shifts[:0:0]
	for _, shift := range shifts {
		if shift.ID != shiftID {
			others = append(others, shift)
		}
	}
	var leaves []LeaveSpan
	if leaveVisible {
		if leaves, err = approvedLeaveBetween(ctx, port, scope, slot.Start.Add(-margin), slot.End.Add(margin), period.loc); err != nil {
			return nil, err
		}
	}

	ranked := RankCoverWithRules(slot, candidates, others, leaves, func(empID string, with []WorkShift) LaborRules {
		p := people[empID]
		return resolvePolicy(
			firstNonEmpty(slot.Role, p.jobTitle),
			firstNonEmpty(p.department, slotDept),
			p.employmentType,
			slotNight || hasNightShift(with, period.loc),
		)
	}, period.loc)
	out := &ShiftCover{
		ShiftStart: slot.Start.UTC().Format(time.RFC3339), ShiftEnd: slot.End.UTC().Format(time.RFC3339),
		Role: slot.Role, Rules: rules, Candidates: []NamedCandidate{}, Considered: len(ranked), LeaveChecked: leaveVisible,
	}
	for _, c := range ranked {
		if c.Eligible {
			out.Eligible++
		}
		if len(out.Candidates) < limit {
			out.Candidates = append(out.Candidates, NamedCandidate{
				CoverCandidate: c, Name: people[c.EmployeeID].name, JobTitle: people[c.EmployeeID].jobTitle,
			})
		}
	}
	fillJobTitles(ctx, port, out.Candidates)
	return out, nil
}

// fillJobTitles reads the job title of each listed candidate that has none
// yet, a few at a time. The employee list may carry names only, so the title
// comes from the employee's record; a record that cannot be read leaves it
// empty.
func fillJobTitles(ctx context.Context, port plugincaps.CRUDPort, candidates []NamedCandidate) {
	group, _ := safe.NewErrGroup(ctx)
	group.SetLimit(titleLookups)
	var mu sync.Mutex
	for i := range candidates {
		if candidates[i].JobTitle != "" {
			continue
		}
		group.Go("scheduling.roster.fill_job_titles", func(gctx context.Context) error {
			row, err := port.Get(gctx, "Employee", candidates[i].EmployeeID)
			if err != nil || row == nil {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			candidates[i].JobTitle = strings.TrimSpace(conv.AsString(row["job_title"]))
			return nil
		})
	}
	_ = group.Wait()
}

// scheduleInCompany reads a schedule of the caller's company.
func (s *Service) scheduleInCompany(ctx context.Context, port plugincaps.CRUDPort, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("schedule id is required")
	}
	schedule, err := port.Get(ctx, schedulingtypes.EntitySchedule, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if schedule == nil ||
		(scope.TenantID != "" && conv.AsString(schedule["tenant_id"]) != scope.TenantID) ||
		(scope.CompanyID != "" && conv.AsString(schedule["company_id"]) != scope.CompanyID) {
		return nil, apperr.NotFound(schedulingtypes.EntitySchedule, id)
	}
	return schedule, nil
}

// liveShiftsBetween reads the company's shifts, or one employee's when
// employeeID is given, that are not cancelled and start in [from, to), a day
// earlier included so a shift running into the window is not missed (no shift
// is longer than a day).
func liveShiftsBetween(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope, employeeID string, from, to time.Time) ([]WorkShift, error) {
	filters := scope.filter(map[string]any{
		"shift_start": map[string]any{
			"$gte": from.Add(-maxShiftLength).UTC().Format(time.RFC3339),
			"$lt":  to.UTC().Format(time.RFC3339),
		},
	})
	if employeeID != "" {
		filters["employee_id"] = employeeID
	}
	rows, err := listAll(ctx, port, schedulingtypes.EntityShift, filters)
	if err != nil {
		return nil, err
	}
	out := make([]WorkShift, 0, len(rows))
	for _, row := range rows {
		if statusOf(row) == schedulingtypes.StatusCancelled {
			continue
		}
		shift, err := workShiftOf(row)
		if err != nil {
			// A stored row the rules cannot read is left out, not fatal.
			continue
		}
		out = append(out, shift)
	}
	return out, nil
}

func workShiftOf(row map[string]any) (WorkShift, error) {
	start, end, err := shiftWindow(row)
	if err != nil {
		return WorkShift{}, err
	}
	return WorkShift{
		ID: conv.AsString(row["id"]), EmployeeID: conv.AsString(row["employee_id"]),
		ScheduleID: conv.AsString(row["schedule_id"]), Start: start, End: end,
		Role: conv.AsString(row["role"]),
	}, nil
}

// approvedLeaveBetween reads the company's approved leave touching the days
// of [from, to) in loc.
func approvedLeaveBetween(ctx context.Context, port plugincaps.CRUDPort, scope rosterScope, from, to time.Time, loc *time.Location) ([]LeaveSpan, error) {
	first := workDay(from, loc).Format(entityplugin.DateOnlyLayout)
	last := workDay(to, loc).AddDate(0, 0, 1).Format(entityplugin.DateOnlyLayout)
	rows, err := listAll(ctx, port, "LeaveRequest", scope.filter(map[string]any{
		"status":     "approved",
		"end_date":   map[string]any{"$gte": first},
		"start_date": map[string]any{"$lt": last},
	}))
	if err != nil {
		return nil, err
	}
	out := make([]LeaveSpan, 0, len(rows))
	for _, row := range rows {
		start, err := entityplugin.ParseDateOnly(row["start_date"], "start_date")
		if err != nil {
			continue
		}
		end, err := entityplugin.ParseDateOnly(row["end_date"], "end_date")
		if err != nil {
			continue
		}
		out = append(out, LeaveSpan{
			EmployeeID: conv.AsString(row["employee_id"]),
			Start:      time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC),
			End:        time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC),
		})
	}
	return out, nil
}

func roundHours(h float64) float64 { return hours(time.Duration(h * float64(time.Hour))) }
