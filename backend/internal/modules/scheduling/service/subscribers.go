package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers takes an employee who has left, or whose last working day
// is set, off every roster after that day, also while scheduling is off: the
// rosters are there again when it is switched on.
func (s *Service) RegisterSubscribers(bus *events.Bus) {
	bus.Subscribe(events.EmployeeTerminated, "scheduling.employee_terminated", s.OnEmployeeTerminated)
	bus.Subscribe(events.EmployeeTerminationDateChanged, "scheduling.employee_termination_date_changed", s.OnEmployeeTerminated)
}

// OnEmployeeTerminated removes work after the employee's final company
// calendar day: their termination date, else the company day the departure
// happened on. It keeps shifts that have started by the time it runs (a
// departure recorded after the last day does not rewrite past rosters) and
// ignores stale departures delivered after a rehire, which clears the date.
// Nobody can work after they left, so no rule of the company keeps a shift.
func (s *Service) OnEmployeeTerminated(ctx context.Context, evt events.Event) error {
	employeeID := strings.TrimSpace(evt.EntityID)
	companyID := strings.TrimSpace(evt.CompanyID)
	if employeeID == "" || strings.TrimSpace(evt.TenantID) == "" || companyID == "" {
		return nil
	}
	ctx = rulehooks.Settled(tenant.WithScope(ctx, tenant.Scope{TenantID: evt.TenantID, CompanyID: companyID}))
	now := s.deps.Now(ctx)
	departed := evt.Timestamp
	if departed.IsZero() {
		departed = now
	}
	return s.inTx(ctx, func(ctx context.Context, port plugincaps.CRUDPort) error {
		rows, _, err := port.ListForUpdate(ctx, "Employee", map[string]any{"id": employeeID, "include_archived": true}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		employee := rows[0]
		if conv.AsString(employee["tenant_id"]) != evt.TenantID || conv.AsString(employee["company_id"]) != companyID {
			return nil
		}
		lastDay, dateErr := entityplugin.ParseDateOnly(employee["termination_date"], "termination_date")
		status := strings.ToLower(strings.TrimSpace(conv.AsString(employee["employment_status"])))
		if status != "terminated" && status != "resigned" && dateErr != nil {
			//nolint:nilerr // intentional fallback/not-found return
			return nil
		}
		zone, err := companyTimezone(ctx, port)
		if err != nil {
			return err
		}
		location, err := time.LoadLocation(zone)
		if err != nil {
			return err
		}
		if dateErr != nil {
			lastDay = departed.In(location)
		}
		cutoffDay := time.Date(lastDay.Year(), lastDay.Month(), lastDay.Day()+1, 0, 0, 0, 0, time.UTC)
		cutoff := localDayStart(cutoffDay, location)
		if cutoff.Before(now) {
			cutoff = now
		}
		filters := map[string]any{"employee_id": employeeID, "shift_start": map[string]any{"$gte": cutoff.UTC().Format(time.RFC3339Nano)}}
		shifts, err := listAll(ctx, port, schedulingtypes.EntityShift, filters)
		if err != nil {
			return err
		}
		schedules := map[string]struct{}{}
		for _, shift := range shifts {
			if statusOf(shift) != schedulingtypes.StatusCancelled {
				schedules[conv.AsString(shift["schedule_id"])] = struct{}{}
			}
		}
		ids := make([]string, 0, len(schedules))
		for sid := range schedules {
			ids = append(ids, sid)
		}
		// A fixed lock order keeps concurrent writers from deadlocking.
		sort.Strings(ids)
		for _, sid := range ids {
			if _, err := lockSchedule(ctx, port, sid); apperr.IsNotFound(err) {
				continue
			} else if err != nil {
				return err
			}
			filters["schedule_id"] = sid
			current, err := listAll(ctx, port, schedulingtypes.EntityShift, filters)
			if err != nil {
				return err
			}
			toCancel := current[:0]
			for _, shift := range current {
				if statusOf(shift) != schedulingtypes.StatusCancelled {
					toCancel = append(toCancel, shift)
				}
			}
			if err := setShiftStatus(ctx, port, toCancel, schedulingtypes.StatusCancelled, now.UTC()); err != nil {
				return err
			}
		}
		return nil
	})
}
