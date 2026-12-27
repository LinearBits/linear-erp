package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// leaveBalanceRow locks the employee's balance row for the leave type and
// year; nil when there is none.
func leaveBalanceFilters(ctx context.Context, employeeID, leaveTypeID string, year int) map[string]any {
	scope := tenant.FromContext(ctx)
	return map[string]any{
		"tenant_id":     scope.TenantID,
		"company_id":    scope.CompanyID,
		"employee_id":   employeeID,
		"leave_type_id": leaveTypeID,
		"year":          year,
	}
}

func (s *DefaultService) leaveBalanceRow(ctx context.Context, employeeID, leaveTypeID string, year int) (map[string]any, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, "LeaveBalance", leaveBalanceFilters(ctx, employeeID, leaveTypeID, year), 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// drawLeaveBalance takes days (> 0) from the employee's balance for the leave
// type and year and returns what it took; asOf is the last leave day in that
// year, by which a monthly-accruing type's days must have been earned. A paid
// leave type with no balance row for the year gets one holding the year's
// entitlement; unpaid leave with no balance row is not capped and draws nothing.
// overBalance draws what is left when that is less than days: the company's
// rule allows the leave all the same.
func (s *DefaultService) drawLeaveBalance(ctx context.Context, employeeID, leaveTypeID string, days float64, year int, asOf time.Time, overBalance bool) (float64, error) {
	if days <= 0 {
		return 0, nil
	}
	row, err := s.leaveBalanceRow(ctx, employeeID, leaveTypeID, year)
	if err != nil {
		return 0, err
	}
	lt, err := s.leaveType(ctx, leaveTypeID)
	if err != nil {
		return 0, err
	}
	available, capped, err := s.leaveAvailable(ctx, employeeID, lt, row, year, asOf)
	if err != nil || !capped {
		return 0, err
	}
	if days > available {
		if !overBalance {
			return 0, insufficientLeave(lt, days, year, available)
		}
		if days = available; days <= 0 {
			return 0, nil
		}
	}
	carryBefore, err := s.leaveCarryIn(ctx, employeeID, lt, year+1)
	if err != nil {
		return 0, err
	}
	if err := s.writeDrawnLeave(ctx, employeeID, lt, row, days, year); err != nil {
		return 0, err
	}
	return days, s.carryForward(ctx, employeeID, lt, year+1, carryBefore)
}

func (s *DefaultService) writeDrawnLeave(ctx context.Context, employeeID string, lt, row map[string]any, days float64, year int) error {
	repo := s.deps.CRUD
	leaveTypeID := conv.AsString(lt["id"])
	if row == nil {
		acc, err := s.leaveAccrualFor(ctx, lt, employeeID)
		if err != nil {
			return err
		}
		opening, err := s.leaveOpening(ctx, employeeID, lt, acc, year)
		if err != nil {
			return err
		}
		scope := tenant.FromContext(ctx)
		_, err = repo.Create(ctx, "LeaveBalance", map[string]any{
			"id":            uuid.New().String(),
			"tenant_id":     scope.TenantID,
			"company_id":    scope.CompanyID,
			"employee_id":   employeeID,
			"leave_type_id": leaveTypeID,
			"year":          year,
			"balance":       opening - days,
			"used_days":     days,
		})
		return err
	}
	_, err := repo.Update(ctx, "LeaveBalance", conv.AsString(row["id"]), map[string]any{
		"balance":   conv.ToFloat64(row["balance"]) - days,
		"used_days": conv.ToFloat64(row["used_days"]) + days,
	})
	return err
}

// carryForward keeps later years' balance rows in step with the year before
// them. A year's row takes in what rolled over from the previous year
// (leaveCarryIn) when it is created; when that previous year's balance later
// changes (leave drawn or returned there, an HR adjustment), before is what
// rolled into year until then, and each existing row from year on gets the
// difference. A later row can go below zero: days it already spent came from
// a carry-over that has since shrunk.
func (s *DefaultService) carryForward(ctx context.Context, employeeID string, lt map[string]any, year int, before float64) error {
	leaveTypeID := conv.AsString(lt["id"])
	for {
		after, err := s.leaveCarryIn(ctx, employeeID, lt, year)
		if err != nil || money.Round(after-before, leaveDayDecimals) == 0 {
			return err
		}
		row, err := s.leaveBalanceRow(ctx, employeeID, leaveTypeID, year)
		if err != nil || row == nil {
			return err
		}
		nextBefore, err := s.leaveCarryIn(ctx, employeeID, lt, year+1)
		if err != nil {
			return err
		}
		if _, err := s.deps.CRUD.Update(ctx, "LeaveBalance", conv.AsString(row["id"]), map[string]any{
			"balance": money.Round(conv.ToFloat64(row["balance"])+after-before, leaveDayDecimals),
		}); err != nil {
			return err
		}
		before, year = nextBefore, year+1
	}
}

// refuseOverBalance refuses a request needing more days in a year than the
// employee has for that year by the request's last day in it, by the rule
// approval draws with (leaveAvailable). Unpaid leave with no balance row is
// not capped.
func (s *DefaultService) refuseOverBalance(ctx context.Context, employeeID, leaveTypeID string, daysByYear map[int]float64, end time.Time) error {
	lt, err := s.leaveType(ctx, leaveTypeID)
	if err != nil {
		return err
	}
	for _, year := range sortedYears(daysByYear) {
		row, err := s.leaveBalanceRow(ctx, employeeID, leaveTypeID, year)
		if err != nil {
			return err
		}
		available, capped, err := s.leaveAvailable(ctx, employeeID, lt, row, year, lastDayIn(year, end))
		if err != nil {
			return err
		}
		if need := daysByYear[year]; capped && need > available {
			return insufficientLeave(lt, need, year, available)
		}
	}
	return nil
}

// returnLeaveBalance gives days (> 0) back to the balance they were drawn
// from. A balance row HR has since removed gets nothing back: the next
// approval provisions a fresh allowance.
func (s *DefaultService) returnLeaveBalance(ctx context.Context, employeeID, leaveTypeID string, days float64, year int) error {
	if days <= 0 {
		return nil
	}
	row, err := s.leaveBalanceRow(ctx, employeeID, leaveTypeID, year)
	if err != nil || row == nil {
		return err
	}
	lt, err := s.leaveType(ctx, leaveTypeID)
	if err != nil {
		return err
	}
	carryBefore, err := s.leaveCarryIn(ctx, employeeID, lt, year+1)
	if err != nil {
		return err
	}
	if _, err := s.deps.CRUD.Update(ctx, "LeaveBalance", conv.AsString(row["id"]), map[string]any{
		"balance":   conv.ToFloat64(row["balance"]) + days,
		"used_days": math.Max(0, conv.ToFloat64(row["used_days"])-days),
	}); err != nil {
		return err
	}
	return s.carryForward(ctx, employeeID, lt, year+1, carryBefore)
}
