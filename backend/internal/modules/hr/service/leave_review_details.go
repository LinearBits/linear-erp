package service

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const leaveReviewBatchLimit = 50

func (s *DefaultService) GetLeaveReviewDetails(ctx context.Context, req types.LeaveReviewDetailsRequest) ([]types.LeaveReviewDetails, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || scope.UserID == "" || scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Forbidden("sign in to a company to review leave")
	}
	auth := s.authorizationPort()
	canDecideChain := auth.CheckPermission(ctx, "approvalworkflow", plugincaps.ActionApprove) == nil
	canDecideLegacy := auth.CheckPermission(ctx, "leaverequest", plugincaps.ActionApprove) == nil
	if !canDecideChain && !canDecideLegacy && auth.CheckPermission(ctx, "approvalworkflow", plugincaps.ActionView) != nil {
		return nil, apperr.Forbidden("leave review access is required")
	}
	if len(req.IDs) > leaveReviewBatchLimit {
		return nil, apperr.Validation("review details are limited to 50 requests at a time")
	}
	result := make([]types.LeaveReviewDetails, 0, len(req.IDs))
	if len(req.IDs) == 0 {
		return result, nil
	}
	err := s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		ctx = approvalchain.RememberStandIns(ctx)
		filters := auth.ApplyDataScopeToFilters(ctx, "LeaveRequest", map[string]any{
			"id": map[string]any{"$in": req.IDs}, "status": "pending",
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		})
		requests, err := s.deps.CRUD.ListData(ctx, "LeaveRequest", filters, leaveReviewBatchLimit, 0)
		if err != nil || len(requests) == 0 {
			return err
		}
		requestIDs := make([]string, len(requests))
		for i, row := range requests {
			requestIDs[i] = conv.AsString(row["id"])
		}
		approvals, err := s.deps.CRUD.ListData(ctx, approvalchain.RequestEntity, map[string]any{
			"entity_id": map[string]any{"$in": requestIDs}, "entity_type": approvalchain.RecordLeaveRequest,
			"status": approvalchain.StatusPending, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		}, leaveReviewBatchLimit, 0)
		if err != nil {
			return err
		}
		byRequest := make(map[string]map[string]any, len(approvals))
		for _, approval := range approvals {
			byRequest[conv.AsString(approval["entity_id"])] = approval
		}
		for _, request := range requests {
			id := conv.AsString(request["id"])
			details, err := s.leaveReviewDetails(ctx, request, byRequest[id], canDecideChain, canDecideLegacy)
			if err != nil {
				return err
			}
			result = append(result, details)
		}
		return nil
	})
	return result, err
}

func (s *DefaultService) leaveReviewDetails(ctx context.Context, request, approval map[string]any, canDecideChain, canDecideLegacy bool) (types.LeaveReviewDetails, error) {
	result := types.LeaveReviewDetails{ID: conv.AsString(request["id"])}
	employeeID := strings.TrimSpace(conv.AsString(request["employee_id"]))
	if approval != nil {
		if !canDecideChain || !approvalchain.IsChainRequest(approval) {
			result.Note = "Your role does not decide approval requests."
			return result, nil
		}
		actor, err := approvalchain.DecidingActor(ctx, approval)
		if err != nil {
			return result, err
		}
		if err := approvalchain.Authorize(approval, actor); err != nil {
			if apperr.IsForbidden(err) {
				result.Note = refusalNote(err)
				return result, nil
			}
			return result, err
		}
		result.Decision = "workflow"
		result.ApprovalID = conv.AsString(approval["id"])
	} else {
		if !canDecideLegacy {
			result.Note = "Your role does not decide leave."
			return result, nil
		}
		if err := s.authorizeLegacyLeaveReviewer(ctx, employeeID, "review"); err != nil {
			if apperr.IsForbidden(err) || apperr.IsNotFound(err) {
				result.Note = refusalNote(err)
				return result, nil
			}
			return result, err
		}
		result.Decision = "direct"
	}
	years, err := s.leaveReviewYears(ctx, employeeID, request)
	result.Years = years
	return result, err
}

func (s *DefaultService) leaveReviewYears(ctx context.Context, employeeID string, row map[string]any) ([]types.LeaveReviewYear, error) {
	start, validStart := mapDate(row, "start_date")
	end, validEnd := mapDate(row, "end_date")
	if !validStart || !validEnd || end.Before(start) {
		return nil, nil
	}
	cal, err := s.callerCompanyCalendar(ctx, start, end)
	if err != nil {
		return nil, err
	}
	_, daysByYear := leaveDaysByYear(start, end, cal)
	leaveTypeID := conv.AsString(row["leave_type_id"])
	leaveType, err := s.leaveType(ctx, leaveTypeID)
	if err != nil {
		return nil, err
	}
	years := make([]types.LeaveReviewYear, 0, len(daysByYear))
	for _, year := range sortedYears(daysByYear) {
		rows, err := s.deps.CRUD.ListData(ctx, "LeaveBalance", leaveBalanceFilters(ctx, employeeID, leaveTypeID, year), 1, 0)
		if err != nil {
			return nil, err
		}
		var balance map[string]any
		if len(rows) > 0 {
			balance = rows[0]
		}
		available, capped, err := s.leaveAvailable(ctx, employeeID, leaveType, balance, year, lastDayIn(year, end))
		if err != nil {
			return nil, err
		}
		part := types.LeaveReviewYear{Year: year, Days: daysByYear[year]}
		if capped {
			part.AvailableDays = &available
		}
		years = append(years, part)
	}
	return years, nil
}

// refusalNote is a refusal's reason as a sentence of its own.
func refusalNote(err error) string {
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) {
		return ""
	}
	first, size := utf8.DecodeRuneInString(refusal.Message)
	if size == 0 {
		return ""
	}
	note := string(unicode.ToUpper(first)) + refusal.Message[size:]
	if !strings.HasSuffix(note, ".") {
		note += "."
	}
	return note
}
