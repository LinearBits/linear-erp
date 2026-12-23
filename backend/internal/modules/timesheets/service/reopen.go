package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReopenTimesheetRequest names an approved timesheet and why it is reopened.
type ReopenTimesheetRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// ReopenTimesheet takes back the approval of a timesheet payroll has paid
// nothing from: it is a draft again, takes the attendance recorded while it
// was approved, and is sent and approved anew. Once a day of it is paid, the
// timesheet is what the payslip shows and stays as it is.
func (s *Service) ReopenTimesheet(ctx context.Context, req ReopenTimesheetRequest) (map[string]any, error) {
	id, reason := strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
	if id == "" || reason == "" {
		return nil, apperr.Validation("say which timesheet to reopen, and why")
	}
	if utf8.RuneCountInString(reason) > entityplugin.MaxRejectionReasonRunes {
		return nil, apperr.Validation(fmt.Sprintf("the reason must be at most %d characters", entityplugin.MaxRejectionReasonRunes))
	}
	return s.applyAndSync(ctx, crud.ApplyActionConfig{
		EntityName:    "Timesheet",
		DefaultAction: "reopen",
		Actions: map[string]crud.ActionFunc{
			"reopen": func(ctx context.Context, data map[string]any) error {
				if err := entityplugin.RejectSelfApprovalOfStored(ctx, s.reviewers(), "Timesheet", data, "timesheet"); err != nil {
					if apperr.IsForbidden(err) {
						return apperr.Forbidden(strings.Replace(apperr.ClientMessage(err), "approve", "reopen", 1))
					}
					return err
				}
				if err := s.rejectOwnEmployeeUser(ctx, data, "reopen"); err != nil {
					return err
				}
				if err := s.applyTimesheetTransition(ctx, "ReopenTimesheet", data, entityplugin.LifecycleTransition{
					From:        []string{"approved"},
					To:          "draft",
					FromMessage: "only approved timesheets can be reopened",
				}); err != nil {
					return err
				}
				if err := s.refusePaidTimesheet(ctx, id); err != nil {
					return err
				}
				data["reopen_reason"] = reason
				data["reopened_at"] = s.deps.Now(ctx).UTC().Format(time.RFC3339)
				data["reopened_by_id"] = tenant.FromContext(ctx).UserID
				return nil
			},
		},
	}, id, "reopen")
}

// refusePaidTimesheet refuses to reopen a timesheet a payroll run took
// entries from, or whose paid hours were corrected with a pay item. The
// entries are locked: a run claims them under the same lock.
func (s *Service) refusePaidTimesheet(ctx context.Context, id string) error {
	entries, _, err := s.deps.CRUD.ListForUpdate(ctx, "TimesheetEntry", map[string]any{"timesheet_id": id, "__skip_total": true}, maxTimesheetEntries, 0)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.TrimSpace(conv.AsString(entry["paid_in_run_id"])) != "" {
			return apperr.Conflict("a payroll run already pays this timesheet, so it cannot be reopened. Correct the paid hours in Payroll instead, or cancel that run first")
		}
	}
	corrections, _, err := s.deps.CRUD.List(ctx, "PayrollPayItem", map[string]any{
		"source_type": "timesheet", "source_id": id, "status": map[string]any{"$ne": "cancelled"}, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(corrections) > 0 {
		return apperr.Conflict("pay items correct this timesheet's hours. Cancel them under Pay items before reopening it")
	}
	return nil
}

// applyAndSync runs a timesheet action with its row locked. A timesheet that
// takes entries again afterwards (sent back or reopened) takes the attendance
// recorded while it was locked, in the same transaction.
func (s *Service) applyAndSync(ctx context.Context, cfg crud.ApplyActionConfig, id, action string) (map[string]any, error) {
	var out map[string]any
	// Read committed: attendance saved while this waited for the row is seen.
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		var err error
		if out, err = crud.ApplyEntityActionLocked(txCtx, s.deps, cfg, id, action); err != nil {
			return err
		}
		if lockedTimesheetStatuses[entityplugin.StatusOf(out)] {
			return nil
		}
		attendance, ok, err := pluginkit.ResolveOptional(txCtx, s.deps.Registry, pluginkit.HRAttendanceCapability)
		if err != nil || !ok {
			return err
		}
		return attendance.SyncTimesheetAttendance(txCtx, id)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
