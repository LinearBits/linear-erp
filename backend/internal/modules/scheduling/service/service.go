// Package service holds the scheduling plugin service layer.
package service

import (
	"context"
	"strings"
	"time"

	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service owns schedule and shift validation, hooks and lifecycle actions.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the scheduling service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

func (s *Service) port(ctx context.Context) (plugincaps.CRUDPort, error) {
	return s.deps.CRUD, nil
}

// inTx runs fn in one transaction with the CRUD port.
func (s *Service) inTx(ctx context.Context, fn func(ctx context.Context, port plugincaps.CRUDPort) error) error {
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port, err := s.port(txCtx)
		if err != nil {
			return err
		}
		return fn(txCtx, port)
	})
}

// lockSchedule loads the schedule row FOR UPDATE. Every shift write and every
// schedule transition locks the schedule first, so publishing, cancelling and
// shift edits of one schedule are serialized.
func lockSchedule(ctx context.Context, port plugincaps.CRUDPort, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("schedule_id is required")
	}
	rows, _, err := port.ListForUpdate(ctx, schedulingtypes.EntitySchedule, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, apperr.NotFound(schedulingtypes.EntitySchedule, id)
	}
	return rows[0], nil
}

func getShift(ctx context.Context, port plugincaps.CRUDPort, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("shift id is required")
	}
	row, err := port.Get(ctx, schedulingtypes.EntityShift, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound(schedulingtypes.EntityShift, id)
	}
	return row, nil
}

// lockShiftSchedule locks the shift's schedule, then re-reads the shift so its
// status reflects any transition that committed while waiting for the lock.
func lockShiftSchedule(ctx context.Context, port plugincaps.CRUDPort, shiftID string) (shift, schedule map[string]any, err error) {
	shift, err = getShift(ctx, port, shiftID)
	if err != nil {
		return nil, nil, err
	}
	schedule, err = lockSchedule(ctx, port, conv.AsString(shift["schedule_id"]))
	if err != nil {
		return nil, nil, err
	}
	shift, err = getShift(ctx, port, shiftID)
	if err != nil {
		return nil, nil, err
	}
	return shift, schedule, nil
}

// scheduleShifts returns the schedule's shifts that are not cancelled.
func scheduleShifts(ctx context.Context, port plugincaps.CRUDPort, scheduleID string) ([]map[string]any, error) {
	all, err := listAll(ctx, port, schedulingtypes.EntityShift, map[string]any{"schedule_id": scheduleID})
	if err != nil {
		return nil, err
	}
	live := all[:0]
	for _, shift := range all {
		if statusOf(shift) != schedulingtypes.StatusCancelled {
			live = append(live, shift)
		}
	}
	return live, nil
}

func listAll(ctx context.Context, port plugincaps.CRUDPort, entity string, filters map[string]any) ([]map[string]any, error) {
	batch := int32(pagination.InternalScanBatch)
	var out []map[string]any
	for offset := int32(0); ; offset += batch {
		page := make(map[string]any, len(filters)+1)
		for k, v := range filters {
			page[k] = v
		}
		page["__skip_total"] = true
		rows, _, err := port.List(ctx, entity, page, batch, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < int(batch) {
			return out, nil
		}
	}
}

func statusOf(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
}

// endedEmploymentStatuses mark an employee who can no longer be scheduled.
var endedEmploymentStatuses = map[string]struct{}{
	"inactive": {}, "terminated": {}, "resigned": {},
}

// requireSchedulableEmployee checks the shift's employee exists in the
// caller's tenant and company and is employed when the shift starts: not
// archived, and not ended, except that a leaver (terminated or resigned)
// works out the shifts starting by the end of their termination date, the
// company's day (OnEmployeeTerminated keeps those).
func requireSchedulableEmployee(ctx context.Context, port plugincaps.CRUDPort, shift map[string]any) error {
	employeeID := strings.TrimSpace(conv.AsString(shift["employee_id"]))
	if employeeID == "" {
		return apperr.Validation("employee_id is required")
	}
	emp, err := port.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	scope := tenant.FromContext(ctx)
	if emp == nil ||
		(scope.TenantID != "" && conv.AsString(emp["tenant_id"]) != scope.TenantID) ||
		(scope.CompanyID != "" && conv.AsString(emp["company_id"]) != scope.CompanyID) {
		return apperr.Validation("employee not found in this company")
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(emp["employment_status"])))
	leaving := strings.ToLower(strings.TrimSpace(conv.AsString(emp["leaving_status"])))
	_, ended := endedEmploymentStatuses[status]
	_, leavingEnded := endedEmploymentStatuses[leaving]
	if !ended && !leavingEnded && !conv.ToBool(emp["archived"]) {
		return nil
	}
	refused := apperr.Validation("employee " + employeeID + " is no longer employed and cannot be scheduled")
	if conv.ToBool(emp["archived"]) || status == "inactive" || leaving == "inactive" {
		return refused
	}
	lastDay, err := entityplugin.ParseDateOnly(emp["termination_date"], "termination_date")
	if err != nil {
		return refused
	}
	start, _, err := shiftWindow(shift)
	if err != nil {
		return err
	}
	zone, err := companyTimezone(ctx, port)
	if err != nil {
		return err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return err
	}
	if start.Before(localDayStart(lastDay.AddDate(0, 0, 1), location)) {
		return nil
	}
	return apperr.Validation("employee " + employeeID + "'s employment ends on " + lastDay.Format(time.DateOnly) +
		"; a shift after it cannot be scheduled")
}

// companyTimezone is the company's IANA timezone, UTC when unset or unknown.
func companyTimezone(ctx context.Context, port plugincaps.CRUDPort) (string, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return "UTC", nil
	}
	company, err := port.Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	name := strings.TrimSpace(conv.AsString(company["timezone"]))
	if name == "" {
		return "UTC", nil
	}
	if _, err := time.LoadLocation(name); err != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return "UTC", nil
	}
	return name, nil
}
