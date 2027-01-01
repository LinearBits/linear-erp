package service

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What becomes of unused days of a leave type when somebody leaves
// (leave_types.leaving_payout).
const (
	leavingPayoutNone    = "none"
	leavingPayoutEarned  = "earned"
	leavingPayoutBalance = "balance"
)

// LeaveToPayOut is the unused leave of the year of the last day, for the types
// the company pays out. "balance" is every day left; "earned" gives a type whose
// whole allowance comes in January only the months worked, so somebody who
// leaves in March is not paid for the rest of the year. Days taken beyond what
// was earned pay out nothing. Leave approved for after the last day is not taken,
// so its days count as unused.
func (s *DefaultService) LeaveToPayOut(ctx context.Context, employeeID string, lastDay time.Time) ([]plugincaps.LeavePayout, error) {
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	leaveTypes, _, err := s.deps.CRUD.List(ctx, "LeaveType", map[string]any{
		"company_id": tenant.FromContext(ctx).CompanyID, "include_archived": true, "__full_row": true, "__skip_total": true,
	}, int32(pagination.InternalScanBatch), 0)
	if err != nil {
		return nil, err
	}
	year := lastDay.Year()
	var out []plugincaps.LeavePayout
	for _, lt := range leaveTypes {
		how := conv.AsString(lt["leaving_payout"])
		if how != leavingPayoutEarned && how != leavingPayoutBalance {
			continue
		}
		id := conv.AsString(lt["id"])
		rows, _, err := s.deps.CRUD.List(ctx, "LeaveBalance", leaveBalanceFilters(ctx, employeeID, id, year), 1, 0)
		if err != nil {
			return nil, err
		}
		var row map[string]any
		if len(rows) > 0 {
			row = rows[0]
		}
		days, capped, err := s.leaveAvailable(ctx, employeeID, lt, row, year, lastDay)
		if err != nil {
			return nil, err
		}
		if !capped {
			continue
		}
		booked, err := s.leaveBookedAfter(ctx, employeeID, id, lastDay)
		if err != nil {
			return nil, err
		}
		for _, leave := range booked {
			days = money.Round(days+leave.after[year], leaveDayDecimals)
		}
		if acc := newLeaveAccrual(lt, employee); how == leavingPayoutEarned && !acc.monthly {
			acc.monthly = true
			days = money.Round(days-(acc.allowance-acc.accrued(year, lastDay)), leaveDayDecimals)
		}
		if days = math.Max(0, days); days > 0 {
			out = append(out, plugincaps.LeavePayout{LeaveTypeID: id, LeaveTypeName: strings.TrimSpace(conv.AsString(lt["name"])), Year: year, Days: days})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LeaveTypeName < out[j].LeaveTypeName })
	return out, nil
}

// bookedLeave is an approved leave that goes on after the last working day.
type bookedLeave struct {
	leaveRecord
	// after is what of the days its approval drew falls after that day, per
	// calendar year.
	after map[int]float64
}

func (s *DefaultService) leaveBookedAfter(ctx context.Context, employeeID, leaveTypeID string, lastDay time.Time) ([]bookedLeave, error) {
	scope := tenant.FromContext(ctx)
	rows, _, err := s.deps.CRUD.List(ctx, "LeaveRequest", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
		"leave_type_id": leaveTypeID, "status": "approved", "__full_row": true, "__skip_total": true,
	}, int32(pagination.InternalScanBatch), 0)
	if err != nil {
		return nil, err
	}
	var out []bookedLeave
	for _, row := range rows {
		end, ok := mapDate(row, "end_date")
		if !ok || !end.After(lastDay) {
			continue
		}
		rec, err := leaveRecordOf(row)
		if err != nil {
			return nil, err
		}
		booked := bookedLeave{leaveRecord: rec, after: rec.deducted}
		if !rec.start.After(lastDay) {
			from := lastDay.AddDate(0, 0, 1)
			cal, err := s.callerCompanyCalendar(ctx, from, end)
			if err != nil {
				return nil, err
			}
			booked.after = map[int]float64{}
			_, days := leaveDaysByYear(from, end, cal)
			for year, n := range days {
				if n = math.Min(n, rec.deducted[year]); n > 0 {
					booked.after[year] = n
				}
			}
		}
		out = append(out, booked)
	}
	return out, nil
}

// releaseLeaveAfterLastDay cancels the approved leave of a type that starts
// after the employee's last working day, ends on that day the one that goes on
// past it, and returns the days not taken to the balance.
func (s *DefaultService) releaseLeaveAfterLastDay(ctx context.Context, employeeID, leaveTypeID string) error {
	if err := lockEmployeeWrites(ctx, leaveRequestLockKey(employeeID), employeeID); err != nil {
		return err
	}
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return err
	}
	lastDay, ok := mapDate(employee, "termination_date")
	if !ok {
		return nil
	}
	booked, err := s.leaveBookedAfter(ctx, employeeID, leaveTypeID, lastDay)
	if err != nil {
		return err
	}
	for _, leave := range booked {
		left, total := map[string]any{}, 0.0
		for _, year := range sortedYears(leave.deducted) {
			if err := s.returnLeaveBalance(ctx, employeeID, leaveTypeID, leave.after[year], year); err != nil {
				return err
			}
			if n := money.Round(leave.deducted[year]-leave.after[year], leaveDayDecimals); n > 0 {
				left[strconv.Itoa(year)] = n
				total += n
			}
		}
		patch := map[string]any{"status": "cancelled", "deducted_days": map[string]any{}}
		if !leave.start.After(lastDay) {
			patch = map[string]any{"end_date": lastDay.Format(time.DateOnly), "days": total, "deducted_days": left}
		}
		if _, err := s.leaveRequests.Update(crud.WithModuleWrite(ctx), leave.id, patch); err != nil {
			return err
		}
	}
	return nil
}

// MoveLeavePayout records paid out leave on the balance it came from.
func (s *DefaultService) MoveLeavePayout(ctx context.Context, employeeID string, payout plugincaps.LeavePayout, back bool, reason string) error {
	days := -payout.Days
	if back {
		days = payout.Days
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if !back {
			if err := s.releaseLeaveAfterLastDay(txCtx, employeeID, payout.LeaveTypeID); err != nil {
				return err
			}
		}
		_, err := s.moveLeaveBalance(rulehooks.Settled(txCtx), types.AdjustLeaveBalanceRequest{
			EmployeeID: employeeID, LeaveTypeID: payout.LeaveTypeID, Year: payout.Year, Days: days, Reason: reason,
		}, days)
		return err
	})
}

// restartLeaveOfRehired starts the leave of somebody hired again after a final
// settlement: what they had earned was paid, and the rest was never earned. In
// the year of the settlement they have what a new hire of that day has, and
// nothing of an earlier year is left to carry over.
func (s *DefaultService) restartLeaveOfRehired(ctx context.Context, employeeID string, hired time.Time) error {
	if s.deps.DB == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	var settled *time.Time
	if err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `
		SELECT max(last_day) FROM final_settlements
		WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = $3 AND status = 'approved'`,
		scope.TenantID, scope.CompanyID, employeeID).Scan(&settled); err != nil {
		return err
	}
	if settled == nil {
		return nil
	}
	leaveTypes, _, err := s.deps.CRUD.List(ctx, "LeaveType", map[string]any{
		"company_id": scope.CompanyID, "include_archived": true, "__full_row": true, "__skip_total": true,
	}, int32(pagination.InternalScanBatch), 0)
	if err != nil {
		return err
	}
	year := settled.Year()
	for _, lt := range leaveTypes {
		if how := conv.AsString(lt["leaving_payout"]); how != leavingPayoutEarned && how != leavingPayoutBalance {
			continue
		}
		id := conv.AsString(lt["id"])
		row, err := s.leaveBalanceRow(ctx, employeeID, id, year)
		if err != nil {
			return err
		}
		if row == nil {
			continue
		}
		due := 0.0
		if hired.Year() == year {
			due = newLeaveAccrual(lt, map[string]any{"hire_date": hired}).entitlement(year)
		}
		days := money.Round(due-conv.ToFloat64(row["balance"]), leaveDayDecimals)
		if days == 0 {
			continue
		}
		if _, err := s.moveLeaveBalance(rulehooks.Settled(ctx), types.AdjustLeaveBalanceRequest{
			EmployeeID: employeeID, LeaveTypeID: id, Year: year, Days: days, Reason: "Hired again after a final settlement",
		}, days); err != nil {
			return err
		}
	}
	return nil
}
