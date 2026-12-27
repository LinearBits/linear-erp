package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Timesheet approval and approval chains: an active chain for timesheets
// whose hour range covers a submitted timesheet routes it through the chain's
// stages in the Approvals inbox, or the company's own approval rule when that
// names timesheets, and the last decision there approves or rejects it
// (applyChainOutcome). A timesheet neither covers is decided directly by a
// reviewer (approveTimesheet, rejectTimesheet), unless the company's overtime
// rule wants its hours approved: the company's default approvers do.

// maxTimesheetEntries bounds how many entries of one timesheet are summed;
// a timesheet covers a pay period.
const maxTimesheetEntries = 1000

// RegisterApprovalOutcome sets how a closed chain request moves its timesheet.
func (s *Service) RegisterApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordTimesheet, s.applyChainOutcome)
}

// timesheetEntries are the entries of the timesheet being submitted.
func (s *Service) timesheetEntries(ctx context.Context, data map[string]any) ([]map[string]any, error) {
	id := strings.TrimSpace(conv.AsString(data["id"]))
	if id == "" || s.deps.CRUD == nil {
		return nil, nil
	}
	return s.deps.CRUD.ListData(ctx, "TimesheetEntry", map[string]any{"timesheet_id": id, "__skip_total": true}, maxTimesheetEntries, 0)
}

// routeApproval creates the approval request of a timesheet being submitted,
// when a chain, the company's approval rule or its overtime rule asks for one.
// Neither the employee nor whoever submitted it may decide it. approved is true
// when the company's approval rule asks nobody about it. It runs in the
// submitting transaction.
func (s *Service) routeApproval(ctx context.Context, data map[string]any, entries []map[string]any, overtime overtimeDecision) (approved bool, err error) {
	id := strings.TrimSpace(conv.AsString(data["id"]))
	if id == "" || s.deps.CRUD == nil {
		return false, nil
	}
	hours := approvalHours(entries)
	requesters := []string{tenant.FromContext(ctx).UserID}
	reference := strings.TrimSpace(conv.AsString(data["name"]))
	if employeeID := strings.TrimSpace(conv.AsString(data["employee_id"])); employeeID != "" {
		employee, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
		if err != nil && !apperr.IsNotFound(err) {
			return false, err
		}
		requesters = append(requesters, conv.AsString(employee["user_id"]))
		if name := strings.TrimSpace(conv.AsString(employee["full_name"])); name != "" {
			reference = name + ", " + reference
		}
	}
	if len(overtime.reasons) > 0 {
		reference += " (" + strings.Join(overtime.reasons, ", ") + ")"
	}
	now := time.Now()
	routed, err := approvalchain.Route(ctx, s.deps.CRUD, approvalchain.RecordTimesheet, id, reference, hours, requesters, now)
	if err != nil || routed != nil {
		return false, err
	}
	if !overtime.needsApproval {
		// Nobody was routed to: either the company's rule names timesheets and
		// asks nobody, or it has none that does.
		return (route.CompanyRule{}).Names(ctx, approvalchain.RecordTimesheet)
	}
	_, err = approvalchain.Open(ctx, s.deps.CRUD, overtimeChain(ctx), approvalchain.RecordTimesheet, id, reference, hours, requesters, now)
	return false, err
}

// overtimeChain asks the company's default approvers.
func overtimeChain(ctx context.Context) approvalchain.Chain {
	var approvers []approvalchain.Approver
	for _, role := range approvalchain.DefaultApproverRoles(ctx, approvalchain.RecordTimesheet) {
		approvers = append(approvers, approvalchain.Approver{Type: approvalchain.ApproverRole, Role: role})
	}
	return approvalchain.Chain{
		ID: "default:timesheet", Name: "Overtime approval", RecordType: approvalchain.RecordTimesheet, Active: true,
		Stages: []approvalchain.Stage{{Name: "Approval", Approver: approvers[0], Others: approvers[1:], RequiredApprovals: 1}},
	}
}

// approvalHours are the hours a timesheet pays.
func approvalHours(entries []map[string]any) float64 {
	var hours float64
	for _, entry := range countedEntries(entries) {
		hours += conv.ToFloat64(entry["hours"])
	}
	return hours
}

// hoursByDay are the hours each day pays.
func hoursByDay(entries []map[string]any) map[time.Time]float64 {
	out := map[time.Time]float64{}
	for _, entry := range countedEntries(entries) {
		if day, ok := entryDate(entry["work_date"]); ok {
			out[day] = money.Round(out[day]+conv.ToFloat64(entry["hours"]), 2)
		}
	}
	return out
}

// countedEntries are the entries that pay, as payroll counts them: voided and
// archived entries do not, and on a day with a manual entry the
// attendance-created entry is superseded.
func countedEntries(entries []map[string]any) []map[string]any {
	manualDays := map[string]bool{}
	for _, entry := range entries {
		if entryCounts(entry) && !isAttendanceEntry(entry) {
			manualDays[conv.AsString(entry["employee_id"])+"|"+entryDay(entry)] = true
		}
	}
	var out []map[string]any
	for _, entry := range entries {
		if !entryCounts(entry) {
			continue
		}
		if isAttendanceEntry(entry) && manualDays[conv.AsString(entry["employee_id"])+"|"+entryDay(entry)] {
			continue
		}
		out = append(out, entry)
	}
	return out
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
	_, err := s.applyAndSync(ctx, crud.ApplyActionConfig{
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
