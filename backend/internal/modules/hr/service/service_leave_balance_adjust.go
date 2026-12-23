package service

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// AdjustLeaveBalance changes an employee's balance of a leave type for a
// year by days (negative takes days away), recording the adjustment with its
// reason and author. A balance that does not exist yet starts from the leave
// type's entitlement for the year. Only HR (employee:edit) adjusts balances; the
// balance cannot go below zero.

// leaveDayDecimals: leave balances are kept in hundredths of a day.
const leaveDayDecimals = 2

func (s *DefaultService) AdjustLeaveBalance(ctx context.Context, req types.AdjustLeaveBalanceRequest) (*types.AdjustLeaveBalanceResponse, error) {
	req.EmployeeID, req.LeaveTypeID, req.Reason = strings.TrimSpace(req.EmployeeID), strings.TrimSpace(req.LeaveTypeID), strings.TrimSpace(req.Reason)
	days := money.Round(req.Days, leaveDayDecimals)
	switch {
	case req.EmployeeID == "" || req.LeaveTypeID == "":
		return nil, apperr.Validation("employee_id and leave_type_id are required")
	case req.Year < 2000 || req.Year > 2100:
		return nil, apperr.Validation("year must be a calendar year")
	case days == 0 || math.Abs(days-req.Days) > 1e-9:
		return nil, apperr.Validation("days must be a non-zero number of days with at most two decimals")
	case req.Reason == "":
		return nil, apperr.Validation("a reason is required to adjust a leave balance")
	}
	if !s.isHR(ctx) {
		return nil, apperr.Forbidden("only HR adjusts leave balances")
	}

	var out *types.AdjustLeaveBalanceResponse
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		employee, err := s.employeeInScope(txCtx, req.EmployeeID)
		if err != nil {
			return err
		}
		// Like approving one's own leave: another HR member adjusts it.
		scope := tenant.FromContext(txCtx)
		if strings.TrimSpace(scope.EmployeeID) == req.EmployeeID ||
			(strings.TrimSpace(scope.UserID) != "" && strings.TrimSpace(conv.AsString(employee["user_id"])) == strings.TrimSpace(scope.UserID)) {
			return apperr.Forbidden("you cannot adjust your own leave balance; another HR member must")
		}
		out, err = s.moveLeaveBalance(txCtx, req, days)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// moveLeaveBalance changes a balance by days and records why, in the caller's
// transaction.
func (s *DefaultService) moveLeaveBalance(txCtx context.Context, req types.AdjustLeaveBalanceRequest, days float64) (*types.AdjustLeaveBalanceResponse, error) {
	scope := tenant.FromContext(txCtx)
	if err := lockKey(txCtx, leaveRequestLockKey(req.EmployeeID)); err != nil {
		return nil, err
	}
	lt, err := s.leaveType(txCtx, req.LeaveTypeID)
	if err != nil {
		return nil, err
	}
	repo := s.deps.CRUD
	carryBefore, err := s.leaveCarryIn(txCtx, req.EmployeeID, lt, req.Year+1)
	if err != nil {
		return nil, err
	}
	row, err := s.leaveBalanceRow(txCtx, req.EmployeeID, req.LeaveTypeID, req.Year)
	if err != nil {
		return nil, err
	}
	var balanceID string
	var balance float64
	if row == nil {
		if paid, ok := lt["is_paid"].(bool); !ok || paid {
			acc, err := s.leaveAccrualFor(txCtx, lt, req.EmployeeID)
			if err != nil {
				return nil, err
			}
			if balance, err = s.leaveOpening(txCtx, req.EmployeeID, lt, acc, req.Year); err != nil {
				return nil, err
			}
		}
		balanceID = uuid.New().String()
		if _, err := repo.Create(txCtx, "LeaveBalance", map[string]any{
			"id": balanceID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"employee_id": req.EmployeeID, "leave_type_id": req.LeaveTypeID, "year": req.Year,
			"balance": balance, "used_days": 0.0,
		}); err != nil {
			return nil, err
		}
	} else {
		balanceID, balance = conv.AsString(row["id"]), conv.ToFloat64(row["balance"])
	}
	after := money.Round(balance+days, leaveDayDecimals)
	if after < 0 {
		return nil, apperr.Validation("the adjustment would leave a negative balance (" + strconv.FormatFloat(balance, 'f', -1, 64) + " days available)")
	}
	if _, err := repo.Update(txCtx, "LeaveBalance", balanceID, map[string]any{"balance": after}); err != nil {
		return nil, err
	}
	if err := s.carryForward(txCtx, req.EmployeeID, lt, req.Year+1, carryBefore); err != nil {
		return nil, err
	}
	adjustmentID := uuid.New().String()
	if _, err := repo.Create(txCtx, "LeaveBalanceAdjustment", map[string]any{
		"id": adjustmentID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"leave_balance_id": balanceID, "employee_id": req.EmployeeID, "leave_type_id": req.LeaveTypeID,
		"year": req.Year, "days": days, "balance_after": after, "reason": req.Reason,
		"created_by_id": nullIfEmpty(scope.UserID),
	}); err != nil {
		return nil, err
	}
	return &types.AdjustLeaveBalanceResponse{LeaveBalanceID: balanceID, AdjustmentID: adjustmentID, Balance: after}, nil
}
