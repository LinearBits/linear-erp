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
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FindShiftCover ranks eligible staff who can cover an open or existing shift
// without violating rest, weekly hours, or consecutive-day rules.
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
		if person.canWorkAt(slot.Start, period.loc) && id != holder {
			candidates = append(candidates, id)
			candRules := resolvePolicy(firstNonEmpty(slot.Role, person.jobTitle), firstNonEmpty(person.department, slotDept), person.employmentType, slotNight)
			if m := rosterMargin(candRules); m > margin {
				margin = m
			}
		}
	}
	sort.Strings(candidates)
	var shifts []WorkShift
	for {
		shifts, err = liveShiftsBetween(ctx, port, scope, "", slot.Start.Add(-margin), slot.End.Add(margin))
		if err != nil {
			return nil, err
		}
		if slotNight {
			break
		}
		maxMargin := margin
		for _, id := range candidates {
			hasNight := false
			for _, s := range shifts {
				if s.EmployeeID == id && s.ID != shiftID && shiftIsNight(s.Start, s.End, period.loc) {
					hasNight = true
					break
				}
			}
			if !hasNight {
				continue
			}
			p := people[id]
			if m := rosterMargin(resolvePolicy(firstNonEmpty(slot.Role, p.jobTitle), firstNonEmpty(p.department, slotDept), p.employmentType, true)); m > maxMargin {
				maxMargin = m
			}
		}
		if maxMargin <= margin {
			break
		}
		margin = maxMargin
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
