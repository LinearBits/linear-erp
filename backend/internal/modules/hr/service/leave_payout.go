package service

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
// was earned pay out nothing.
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

// MoveLeavePayout records paid out leave on the balance it came from.
func (s *DefaultService) MoveLeavePayout(ctx context.Context, employeeID string, payout plugincaps.LeavePayout, back bool, reason string) error {
	days := -payout.Days
	if back {
		days = payout.Days
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, err := s.moveLeaveBalance(txCtx, types.AdjustLeaveBalanceRequest{
			EmployeeID: employeeID, LeaveTypeID: payout.LeaveTypeID, Year: payout.Year, Days: days, Reason: reason,
		}, days)
		return err
	})
}
