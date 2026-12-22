package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires timesheet lifecycle helpers into the platform function registry.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "getPendingTimesheetApprovalIds", svc.GetPendingTimesheetApprovalIDs,
		functions.WithPermission("timesheet", plugincaps.ActionView), functions.WithReadOnly())
	// Submitting routes the timesheet through its approval chain in the same
	// transaction.
	functions.RegisterMapLifecycleLocked(registry, "submitTimesheet", "timesheet",
		"timesheet", plugincaps.ActionEdit, svc.deps, svc.SubmitTimesheet)
	// Approval is a distinct authority from filling in a timesheet.
	// Approve and reject compete for the same submitted row, so both run with
	// it locked.
	functions.RegisterMapLifecycleLocked(registry, "approveTimesheet", "timesheet",
		"timesheet", plugincaps.ActionApprove, svc.deps, svc.ApproveTimesheet)
	functions.RegisterTyped(registry, "rejectTimesheet", svc.RejectTimesheet,
		functions.WithPermission("timesheet", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "timesheet", ReasonKey: "reason", ReasonRequired: true}))
	// Undoing an approval is the approver's duty.
	functions.RegisterTyped(registry, "reopenTimesheet", svc.ReopenTimesheet,
		functions.WithPermission("timesheet", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "timesheet", Verb: "reopen", ReasonKey: "reason", ReasonRequired: true}))
}
