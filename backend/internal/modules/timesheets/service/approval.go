package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Timesheet approval and approval chains: an active chain for timesheets
// whose hour range covers a submitted timesheet routes it through the chain's
// stages in the Approvals inbox, and the chain's last decision approves or
// rejects it (applyChainOutcome). A timesheet no chain covers is decided
// directly by a reviewer (approveTimesheet, rejectTimesheet).

// maxTimesheetEntries bounds how many entries of one timesheet are summed;
// a timesheet covers a pay period.
const maxTimesheetEntries = 1000

// RegisterApprovalOutcome sets how a closed chain request moves its timesheet.
func (s *Service) RegisterApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordTimesheet, s.applyChainOutcome)
}

// routeApproval creates the chain request for a timesheet being submitted,
// when an active chain covers its hours. Neither the employee nor whoever
// submitted it may decide it. It runs in the submitting transaction.
func (s *Service) routeApproval(ctx context.Context, data map[string]any) error {
	id := strings.TrimSpace(conv.AsString(data["id"]))
	if id == "" || s.deps.CRUD == nil {
		return nil
	}
	entries, err := s.deps.CRUD.ListData(ctx, "TimesheetEntry", map[string]any{"timesheet_id": id, "__skip_total": true}, maxTimesheetEntries, 0)
	if err != nil {
		return err
	}
	hours := approvalHours(entries)
	requesters := []string{tenant.FromContext(ctx).UserID}
	reference := strings.TrimSpace(conv.AsString(data["name"]))
	if employeeID := strings.TrimSpace(conv.AsString(data["employee_id"])); employeeID != "" {
		employee, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		requesters = append(requesters, conv.AsString(employee["user_id"]))
		if name := strings.TrimSpace(conv.AsString(employee["full_name"])); name != "" {
			reference = name + ", " + reference
		}
	}
	_, err = approvalchain.Route(ctx, s.deps.CRUD, approvalchain.RecordTimesheet, id, reference, hours, requesters, time.Now())
	return err
}

// approvalHours are the hours a timesheet pays, as payroll counts them: voided
// and archived entries do not count, and on a day with a manual entry the
// attendance-created entry is superseded.
func approvalHours(entries []map[string]any) float64 {
	manualDays := map[string]bool{}
	for _, entry := range entries {
		if entryCounts(entry) && !isAttendanceEntry(entry) {
			manualDays[conv.AsString(entry["employee_id"])+"|"+entryDay(entry)] = true
		}
	}
	var hours float64
	for _, entry := range entries {
		if !entryCounts(entry) {
			continue
		}
		if isAttendanceEntry(entry) && manualDays[conv.AsString(entry["employee_id"])+"|"+entryDay(entry)] {
			continue
		}
		hours += conv.ToFloat64(entry["hours"])
	}
	return hours
}

func entryCounts(entry map[string]any) bool {
	return entityplugin.StatusOf(entry) != "voided" && !conv.ToBool(entry["voided"]) && !conv.ToBool(entry["archived"])
}

func entryDay(entry map[string]any) string {
	if day, ok := entryDate(entry["work_date"]); ok {
		return day.Format(time.DateOnly)
	}
	return conv.AsString(entry["work_date"])
}

// refuseChainedDecision refuses a direct decision on a timesheet that waits
// for its approval chain: the chain's approvers decide it in the Approvals
// inbox. The pending request stays locked until the caller's transaction
// ends, so a decision there cannot cross this one.
func (s *Service) refuseChainedDecision(ctx context.Context, data map[string]any) error {
	if s.deps.CRUD == nil {
		return nil
	}
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordTimesheet, conv.AsString(data["id"]))
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Conflict("This timesheet is waiting for its approval chain. Its approvers decide it in the Approvals inbox.")
	}
	return nil
}

// applyChainOutcome approves or rejects the timesheet whose chain request
// just closed, in the transaction that records the decision. The chain's
// approvers are the authority: the reviewer checks of a direct decision do
// not apply.
func (s *Service) applyChainOutcome(ctx context.Context, timesheetID, decision, reason string) error {
	var transition entityplugin.LifecycleTransition
	switch decision {
	case approvalchain.StatusApproved:
		transition = entityplugin.LifecycleTransition{From: []string{"submitted"}, To: "approved", FromMessage: "the timesheet is no longer submitted"}
	case approvalchain.StatusRejected:
		transition = entityplugin.LifecycleTransition{From: []string{"submitted"}, To: "rejected", FromMessage: "the timesheet is no longer submitted"}
	default:
		return apperr.Validation("unknown approval decision " + decision)
	}
	_, err := crud.ApplyEntityActionLocked(ctx, s.deps, crud.ApplyActionConfig{
		EntityName:    "Timesheet",
		DefaultAction: decision,
		Actions: map[string]crud.ActionFunc{
			decision: func(ctx context.Context, data map[string]any) error {
				if err := s.applyTimesheetTransition(ctx, "ApplyChainOutcome", data, transition); err != nil {
					return err
				}
				if decision == approvalchain.StatusRejected {
					reason = strings.TrimSpace(reason)
					if reason == "" {
						reason = "Rejected in the approval request."
					}
					data["rejection_reason"] = reason
				}
				return nil
			},
		},
	}, timesheetID, decision)
	return err
}
