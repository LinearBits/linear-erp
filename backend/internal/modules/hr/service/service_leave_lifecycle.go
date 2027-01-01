package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// leaveRecord is a leave request row read for a lifecycle action.
type leaveRecord struct {
	id, employeeID, leaveTypeID, status string
	start, end                          time.Time
	// deducted is what approval drew from the balance, per calendar year.
	deducted  map[int]float64
	createdAt time.Time
	createdBy string
	payload   map[string]any
}

// lockLeave loads a leave request of the caller's company with its row
// locked, so concurrent approve/reject/cancel calls see each other's result.
func (s *DefaultService) lockLeave(ctx context.Context, id string) (leaveRecord, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(id) == "" {
		return leaveRecord{}, apperr.Validation("id is required")
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, "LeaveRequest", map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
	}, 1, 0)
	if err != nil {
		return leaveRecord{}, err
	}
	if len(rows) == 0 || scope.CompanyID == "" || conv.AsString(rows[0]["company_id"]) != scope.CompanyID {
		return leaveRecord{}, apperr.NotFound("LeaveRequest", id)
	}
	return leaveRecordOf(rows[0])
}

func leaveRecordOf(row map[string]any) (leaveRecord, error) {
	rec := leaveRecord{
		id:          conv.AsString(row["id"]),
		employeeID:  strings.TrimSpace(conv.AsString(row["employee_id"])),
		leaveTypeID: strings.TrimSpace(conv.AsString(row["leave_type_id"])),
		status:      strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))),
		createdAt:   conv.ToTime(row["created_at"]),
		createdBy:   strings.TrimSpace(conv.AsString(row["created_by_id"])),
	}
	rec.payload, _ = conv.JSONObject(row["raw_payload"])
	rec.start, _ = mapDate(row, "start_date")
	rec.end, _ = mapDate(row, "end_date")
	var err error
	if rec.deducted, err = parseDeductedDays(row["deducted_days"]); err != nil {
		return leaveRecord{}, err
	}
	return rec, nil
}

// parseDeductedDays reads leave_requests.deducted_days ({"2026": 3}).
func parseDeductedDays(raw any) (map[int]float64, error) {
	var m map[string]any
	switch v := raw.(type) {
	case nil:
		return map[int]float64{}, nil
	case map[string]any:
		m = v
	case string:
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return nil, fmt.Errorf("leave request deducted_days: %w", err)
		}
	case []byte:
		if err := json.Unmarshal(v, &m); err != nil {
			return nil, fmt.Errorf("leave request deducted_days: %w", err)
		}
	default:
		return nil, fmt.Errorf("leave request deducted_days has type %T", raw)
	}
	out := make(map[int]float64, len(m))
	for k, v := range m {
		year, err := strconv.Atoi(k)
		if err != nil {
			return nil, fmt.Errorf("leave request deducted_days year %q: %w", k, err)
		}
		out[year] = conv.ToFloat64(v)
	}
	return out, nil
}

// reviewableLeave locks a leave request for approval or rejection: it must be
// pending, its employee in the caller's company, and not the caller's own
// (by the session's employee or the employee's linked user).
func (s *DefaultService) reviewableLeave(ctx context.Context, id, verb string) (leaveRecord, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" {
		return leaveRecord{}, apperr.Forbidden("reviewing leave requires a signed-in user")
	}
	rec, err := s.lockLeave(ctx, id)
	if err != nil {
		return leaveRecord{}, err
	}
	if rec.status != "pending" {
		return leaveRecord{}, apperr.Validation("leave request is not pending")
	}
	return rec, s.authorizeLegacyLeaveReviewer(ctx, rec.employeeID, verb)
}

func (s *DefaultService) authorizeLegacyLeaveReviewer(ctx context.Context, employeeID, verb string) error {
	scope := tenant.FromContext(ctx)
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return err
	}
	own := strings.TrimSpace(scope.EmployeeID) != "" && strings.TrimSpace(scope.EmployeeID) == employeeID
	if own || strings.TrimSpace(conv.AsString(employee["user_id"])) == strings.TrimSpace(scope.UserID) {
		return apperr.Forbidden("you cannot " + verb + " your own leave request")
	}
	// Only the employee's manager, or HR, decides their leave.
	if !s.isHR(ctx) {
		reviewer, err := s.ownEmployeeID(ctx)
		if err != nil || reviewer == "" || strings.TrimSpace(conv.AsString(employee["manager_id"])) != reviewer {
			return apperr.Forbidden("only the employee's manager or HR can " + verb + " this leave request")
		}
	}
	return nil
}

func (s *DefaultService) ApproveLeaveRequest(
	ctx context.Context,
	req types.ApproveLeaveRequest,
) (*types.LeaveRequestResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ApproveLeaveRequest")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ApproveLeaveRequest")

	var row map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// The row lock makes a second concurrent approval see "approved" and
		// stop, so the balance is drawn once.
		rec, err := s.reviewableLeave(txCtx, req.ID, "approve")
		if err != nil {
			return err
		}
		if err := s.refuseChainedLeaveDecision(txCtx, rec.id); err != nil {
			return err
		}
		row, err = s.approveLockedLeave(txCtx, rec, tenant.FromContext(txCtx).UserID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return leaveResponse(row)
}

// approveLockedLeave approves a pending leave request the caller has locked
// (lockLeave): it asks the company's leave rule again, draws the working days
// from the employee's balance, per calendar year, and records who approved it
// and the rules of the company that decided, decided before it among them.
func (s *DefaultService) approveLockedLeave(ctx context.Context, rec leaveRecord, approver string, decided ...logicinvoke.Decision) (map[string]any, error) {
	if rec.start.IsZero() || rec.end.IsZero() {
		return nil, apperr.Validation("the leave request has no valid dates")
	}
	// Serializes balance provisioning with the employee's other approvals.
	if err := lockEmployeeWrites(ctx, leaveRequestLockKey(rec.employeeID), rec.employeeID); err != nil {
		return nil, err
	}
	if err := s.checkLeaveEmployment(ctx, rec.employeeID, rec.start, rec.end, true); err != nil {
		return nil, err
	}
	cal, err := s.callerCompanyCalendar(ctx, rec.start, rec.end)
	if err != nil {
		return nil, err
	}
	days, daysByYear := leaveDaysByYear(rec.start, rec.end, cal)
	if days <= 0 {
		return nil, apperr.Validation("The dates you picked are all weekends or public holidays.")
	}
	leaveType, err := s.leaveType(ctx, rec.leaveTypeID)
	if err != nil {
		return nil, err
	}
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	policy, err := s.leavePolicyAtApproval(ctx, rec, leavePlan{
		employeeID: rec.employeeID, leaveType: leaveType, start: leaveDate(rec.start), end: leaveDate(rec.end), days: days, daysByYear: daysByYear,
	})
	if err != nil {
		return nil, err
	}
	// A request spanning New Year draws each year's days from that year's
	// balance; what was drawn is recorded for cancellation.
	deducted := map[string]any{}
	for _, year := range sortedYears(daysByYear) {
		drawn, err := s.drawLeaveBalance(ctx, rec.employeeID, rec.leaveTypeID, daysByYear[year], year, lastDayIn(year, rec.end), policy.source.Own())
		if err != nil {
			return nil, err
		}
		if drawn > 0 {
			deducted[strconv.Itoa(year)] = drawn
		}
	}
	changes := map[string]any{
		"status":        "approved",
		"approved_by":   approver,
		"approved_at":   time.Now().UTC(),
		"days":          days,
		"deducted_days": deducted,
	}
	if payload, ok := logicinvoke.PayloadWithDecisions(rec.payload, append(decided, decisions.List()...)); ok {
		if policy.source.Own() {
			payload["deduct_pay"] = policy.deductPay
		}
		changes["raw_payload"] = payload
	}
	return s.leaveRequests.Update(crud.WithModuleWrite(ctx), rec.id, changes)
}

// rejectLockedLeave rejects a pending leave request the caller has locked,
// recording the caller as the reviewer and the reason.
func (s *DefaultService) rejectLockedLeave(ctx context.Context, rec leaveRecord, reason string) (map[string]any, error) {
	var rejection any
	if reason = strings.TrimSpace(reason); reason != "" {
		rejection = reason
	}
	return s.leaveRequests.Update(crud.WithModuleWrite(ctx), rec.id, map[string]any{
		"status":           "rejected",
		"approved_by":      tenant.FromContext(ctx).UserID,
		"approved_at":      time.Now().UTC(),
		"rejection_reason": rejection,
	})
}

func (s *DefaultService) RejectLeaveRequest(
	ctx context.Context,
	req types.RejectLeaveRequest,
) (*types.LeaveRequestResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RejectLeaveRequest")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "RejectLeaveRequest")

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("a reason is required to reject a leave request")
	}
	var row map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rec, err := s.reviewableLeave(txCtx, req.ID, "reject")
		if err != nil {
			return err
		}
		if err := s.refuseChainedLeaveDecision(txCtx, rec.id); err != nil {
			return err
		}
		row, err = s.rejectLockedLeave(txCtx, rec, reason)
		return err
	})
	if err != nil {
		return nil, err
	}
	return leaveResponse(row)
}

// CancelLeaveRequest withdraws a pending request, or cancels approved leave
// that has not started yet and returns exactly the days its approval drew
// from the balance.
func (s *DefaultService) CancelLeaveRequest(
	ctx context.Context,
	req types.CancelLeaveRequest,
) (*types.LeaveRequestResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CancelLeaveRequest")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "CancelLeaveRequest")

	var row map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rec, err := s.lockLeave(txCtx, req.ID)
		if err != nil {
			return err
		}
		if _, err := s.leaveSubject(txCtx, rec.employeeID); err != nil {
			return err
		}
		switch rec.status {
		case "pending":
			// Nobody will decide a withdrawn request: its pending approval
			// request goes with it.
			if err := route.CancelPendingApprovalWorkflow(txCtx, s.deps.CRUD, approvalchain.RecordLeaveRequest, rec.id); err != nil {
				return err
			}
		case "approved":
			if !rec.start.After(s.companyToday(txCtx)) {
				return apperr.Validation("Leave that has already started cannot be cancelled.")
			}
			// In year order, as approval draws: returns carry into later
			// years' rows, which are then locked in the same order.
			for _, year := range sortedYears(rec.deducted) {
				if err := s.returnLeaveBalance(txCtx, rec.employeeID, rec.leaveTypeID, rec.deducted[year], year); err != nil {
					return err
				}
			}
		default:
			return apperr.Validation("only pending or approved leave requests can be cancelled")
		}
		row, err = s.leaveRequests.Update(crud.WithModuleWrite(txCtx), rec.id, map[string]any{
			"status":        "cancelled",
			"deducted_days": map[string]any{},
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return leaveResponse(row)
}
