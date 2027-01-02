package service

import (
	"context"
	"sort"
	"strings"
	"time"

	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PublishSchedule publishes a draft schedule and all its shifts in one
// transaction. Publishing a published schedule returns it unchanged. Shifts
// that break the company's own scheduling.roster_policy are not published.
func (s *Service) PublishSchedule(ctx context.Context, id string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.PublishSchedule")
	defer span.End()
	var out map[string]any
	err := s.inTx(ctx, func(ctx context.Context, port plugincaps.CRUDPort) error {
		schedule, err := lockSchedule(ctx, port, id)
		if err != nil {
			return err
		}
		switch statusOf(schedule) {
		case schedulingtypes.StatusPublished:
			out = schedule
			return nil
		case schedulingtypes.StatusDraft:
		default:
			return apperr.Conflict("only a draft schedule can be published")
		}
		shifts, err := scheduleShifts(ctx, port, id)
		if err != nil {
			return err
		}
		if len(shifts) == 0 {
			return apperr.Validation("add at least one shift before publishing the schedule")
		}
		// Each employee's last shift decides: a leaver works out only the
		// shifts up to their last day.
		last := map[string]map[string]any{}
		lastStart := map[string]time.Time{}
		for _, shift := range shifts {
			if err := checkShiftInSchedule(shift, schedule); err != nil {
				return err
			}
			emp := strings.TrimSpace(conv.AsString(shift["employee_id"]))
			start, _, _ := shiftWindow(shift)
			if _, seen := last[emp]; !seen || start.After(lastStart[emp]) {
				last[emp], lastStart[emp] = shift, start
			}
		}
		employees := make([]string, 0, len(last))
		for emp := range last {
			employees = append(employees, emp)
		}
		sort.Strings(employees)
		for _, emp := range employees {
			if err := requireSchedulableEmployee(ctx, port, last[emp]); err != nil {
				return err
			}
		}
		if err := requireRosterPolicyForSchedule(ctx, port, schedule, shifts); err != nil {
			return err
		}
		now := s.deps.Now(ctx).UTC()
		if err := setShiftStatus(ctx, port, shifts, schedulingtypes.StatusPublished, now); err != nil {
			return err
		}
		out, err = port.Update(ctx, schedulingtypes.EntitySchedule, id, map[string]any{
			"status":       schedulingtypes.StatusPublished,
			"published_at": now,
			"updated_at":   now,
		})
		if err != nil {
			return err
		}
		return crud.PublishStatusChange(ctx, schedulingtypes.EntitySchedule, id, schedule, out)
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

// CancelSchedule cancels a draft or published schedule and its shifts.
// Cancelling a cancelled schedule returns it unchanged.
func (s *Service) CancelSchedule(ctx context.Context, id string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.CancelSchedule")
	defer span.End()
	var out map[string]any
	err := s.inTx(ctx, func(ctx context.Context, port plugincaps.CRUDPort) error {
		schedule, err := lockSchedule(ctx, port, id)
		if err != nil {
			return err
		}
		if statusOf(schedule) == schedulingtypes.StatusCancelled {
			out = schedule
			return nil
		}
		shifts, err := scheduleShifts(ctx, port, id)
		if err != nil {
			return err
		}
		now := s.deps.Now(ctx).UTC()
		if err := setShiftStatus(ctx, port, shifts, schedulingtypes.StatusCancelled, now); err != nil {
			return err
		}
		out, err = port.Update(ctx, schedulingtypes.EntitySchedule, id, map[string]any{
			"status":     schedulingtypes.StatusCancelled,
			"updated_at": now,
		})
		if err != nil {
			return err
		}
		return crud.PublishStatusChange(ctx, schedulingtypes.EntitySchedule, id, schedule, out)
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

// CancelShift cancels one published shift (a draft shift is deleted instead).
// Cancelling a cancelled shift returns it unchanged.
func (s *Service) CancelShift(ctx context.Context, id string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.CancelShift")
	defer span.End()
	var out map[string]any
	err := s.inTx(ctx, func(ctx context.Context, port plugincaps.CRUDPort) error {
		shift, _, err := lockShiftSchedule(ctx, port, id)
		if err != nil {
			return err
		}
		switch statusOf(shift) {
		case schedulingtypes.StatusCancelled:
			out = shift
			return nil
		case schedulingtypes.StatusPublished:
		default:
			return apperr.Conflict("only a published shift can be cancelled; delete a draft shift instead")
		}
		out, err = port.Update(ctx, schedulingtypes.EntityShift, id, map[string]any{
			"status":     schedulingtypes.StatusCancelled,
			"updated_at": s.deps.Now(ctx).UTC(),
		})
		if err != nil {
			return err
		}
		return crud.PublishStatusChange(ctx, schedulingtypes.EntityShift, id, shift, out)
	})
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

// setShiftStatus moves the schedule's shifts to status, each publishing its
// status change as a write through the Shift service would.
func setShiftStatus(ctx context.Context, port plugincaps.CRUDPort, shifts []map[string]any, status string, now time.Time) error {
	for _, shift := range shifts {
		id := conv.AsString(shift["id"])
		written, err := port.Update(ctx, schedulingtypes.EntityShift, id, map[string]any{
			"status":     status,
			"updated_at": now,
		})
		if err != nil {
			return err
		}
		if err := crud.PublishStatusChange(ctx, schedulingtypes.EntityShift, id, shift, written); err != nil {
			return err
		}
	}
	return nil
}

// MyShiftsRequest selects the caller's shifts overlapping [from, to) in the
// company's timezone. Both default: from yesterday, to two weeks after from.
type MyShiftsRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

const (
	myShiftsDefaultDays = 14
	myShiftsMaxDays     = 62
)

// MyShifts lists the published shifts of the employee linked to the caller,
// ordered by start. A caller with no employee record has no shifts.
func (s *Service) MyShifts(ctx context.Context, req MyShiftsRequest) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, apperr.Forbidden("a company employee session is required")
	}
	port, err := s.port(ctx)
	if err != nil {
		return nil, err
	}
	loc := companyday.Location(ctx, port, scope.CompanyID)
	from, to, err := myShiftsRange(req, s.deps.Now(ctx).In(loc))
	if err != nil {
		return nil, err
	}
	employeeID, err := callerEmployeeID(ctx, port)
	if err != nil {
		return nil, err
	}
	if employeeID == "" {
		return []map[string]any{}, nil
	}
	rows, err := listAll(ctx, port, schedulingtypes.EntityShift, map[string]any{
		"employee_id": employeeID,
		"status":      schedulingtypes.StatusPublished,
		"shift_start": map[string]any{"$lt": to.UTC().Format(time.RFC3339)},
		"shift_end":   map[string]any{"$gt": from.UTC().Format(time.RFC3339)},
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":          row["id"],
			"schedule_id": row["schedule_id"],
			"shift_start": row["shift_start"],
			"shift_end":   row["shift_end"],
			"role":        row["role"],
			"location":    row["location"],
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, _ := parseInstant(out[i]["shift_start"])
		b, _ := parseInstant(out[j]["shift_start"])
		return a.Before(b)
	})
	return out, nil
}

// callerEmployeeID is the caller's employee record in the current company:
// the employee linked to the user account there, else the session's employee
// verified in the current company.
func callerEmployeeID(ctx context.Context, port plugincaps.CRUDPort) (string, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) != "" {
		filter := map[string]any{"user_id": scope.UserID}
		if scope.TenantID != "" {
			filter["tenant_id"] = scope.TenantID
		}
		if scope.CompanyID != "" {
			filter["company_id"] = scope.CompanyID
		}
		rows, _, err := port.List(ctx, "Employee", filter, 1, 0)
		if err != nil {
			return "", err
		}
		if len(rows) > 0 {
			return conv.AsString(rows[0]["id"]), nil
		}
	}
	scopedID := strings.TrimSpace(scope.EmployeeID)
	if scopedID == "" {
		return "", nil
	}
	row, err := port.Get(ctx, "Employee", scopedID)
	if apperr.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if row == nil || conv.ToBool(row["archived"]) {
		return "", nil
	}
	if scope.CompanyID != "" && conv.AsString(row["company_id"]) != scope.CompanyID {
		return "", nil
	}
	if scope.TenantID != "" && conv.AsString(row["tenant_id"]) != scope.TenantID {
		return "", nil
	}
	if linkedUser := strings.TrimSpace(conv.AsString(row["user_id"])); linkedUser != "" && scope.UserID != "" && linkedUser != scope.UserID {
		return "", nil
	}
	return scopedID, nil
}

func myShiftsRange(req MyShiftsRequest, now time.Time) (time.Time, time.Time, error) {
	loc := now.Location()
	today := companyday.Date(now, loc)
	from := today.AddDate(0, 0, -1)
	if strings.TrimSpace(req.From) != "" {
		d, err := entityplugin.ParseDateOnly(req.From, "from")
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		from = d
	}
	to := from.AddDate(0, 0, myShiftsDefaultDays)
	if strings.TrimSpace(req.To) != "" {
		d, err := entityplugin.ParseDateOnly(req.To, "to")
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		to = d
	}
	if !to.After(from) {
		return time.Time{}, time.Time{}, apperr.Validation("to must be after from")
	}
	if to.After(from.AddDate(0, 0, myShiftsMaxDays)) {
		return time.Time{}, time.Time{}, apperr.Validation("the range can be at most 62 days")
	}
	return localDayStart(from, loc), localDayStart(to, loc), nil
}
