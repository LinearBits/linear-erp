package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterStaffRecordFunctions registers checking employees' documents and
// the list of dates that come up. The documents and contracts themselves are
// kept through the entity API.
func RegisterStaffRecordFunctions(registry *functions.Registry, svc *StaffRecords) {
	functions.RegisterTyped(registry, "verifyEmployeeDocument", svc.VerifyEmployeeDocument,
		functions.WithPermission(documentResource, plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employeeDocument"}))
	functions.RegisterTyped(registry, "rejectEmployeeDocument", svc.RejectEmployeeDocument,
		functions.WithPermission(documentResource, plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employeeDocument", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "getStaffDatesComingUp", svc.GetStaffDatesComingUp,
		functions.WithPermission(documentResource, plugincaps.ActionApprove), functions.WithReadOnly())
}

// RegisterFunctions maps the HR service methods to the function registry.
func RegisterFunctions(registry *functions.Registry, svc Service) {
	// Leave is self-service: an employee requests and withdraws their own
	// (HR, with employee:edit, may act for anyone). Approving and rejecting
	// is the requester's manager's or HR's decision (see reviewableLeave).
	functions.RegisterTyped(registry, "createLeaveRequest", svc.CreateLeaveRequest, functions.WithAllowAll())
	functions.RegisterTyped(registry, "cancelLeaveRequest", svc.CancelLeaveRequest, functions.WithAllowAll(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "leaveRequest"}))
	// The working days a request would book, before it is sent (no write).
	functions.RegisterTyped(registry, "previewLeaveRequest", svc.PreviewLeaveRequest, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getLeaveReviewDetails", svc.GetLeaveReviewDetails,
		functions.WithPermission("leaverequest", plugincaps.ActionView), functions.WithReadOnly())
	// My leave: the caller's own leave types, balances and requests, so staff
	// without HR access request and follow their leave from My Profile.
	functions.RegisterTyped(registry, "getMyLeave", svc.GetMyLeave, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "adjustLeaveBalance", svc.AdjustLeaveBalance,
		functions.WithPermission("employee", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "approveLeaveRequest", svc.ApproveLeaveRequest,
		functions.WithPermission("leaverequest", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "leaveRequest"}))
	functions.RegisterTyped(registry, "rejectLeaveRequest", svc.RejectLeaveRequest,
		functions.WithPermission("leaverequest", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "leaveRequest", ReasonKey: "reason", ReasonRequired: true}))
	// Self-service time clock: the employee is the caller's own, resolved
	// server-side, so any signed-in user may call these.
	functions.RegisterTyped(registry, "clockAttendance", svc.ClockAttendance, functions.WithAllowAll())
	functions.RegisterTyped(registry, "getMyAttendance", svc.GetMyAttendance, functions.WithAllowAll(), functions.WithReadOnly())
	// Days whose timesheet was already sent or approved when the attendance
	// changed: pay goes by the timesheet until it is reopened or corrected.
	functions.RegisterTyped(registry, "getAttendanceNotOnTimesheet", svc.GetAttendanceNotOnTimesheet,
		functions.WithPermission("employee", plugincaps.ActionView), functions.WithReadOnly())
	// My Profile: the caller's own employee record and its self-service fields.
	functions.RegisterTyped(registry, "getMyEmployeeProfile", svc.GetMyEmployeeProfile, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "updateMyEmployeeProfile", svc.UpdateMyEmployeeProfile, functions.WithAllowAll())
	// Pay and job changes that take effect on their date, their history, and
	// leavers: somebody with a last working day ahead keeps their access until
	// it is over, unless closeEmployeeAccess ends it now.
	functions.RegisterTyped(registry, "changeEmployeePay", svc.ChangeEmployeePay,
		functions.WithPermission("employeecompensation", plugincaps.ActionEdit), functions.WithRecord("Employee", "employee_id"))
	functions.RegisterTyped(registry, "changeEmployeeJob", svc.ChangeEmployeeJob,
		functions.WithPermission("employee", plugincaps.ActionEdit))
	// Withdrawing a change needs the right to make one of its kind: a payroll
	// clerk who may set pay need not be allowed to edit employees. The function
	// checks that itself, once it knows the kind.
	functions.RegisterTyped(registry, "cancelEmployeeChange", svc.CancelEmployeeChange,
		functions.WithPermission("employee", plugincaps.ActionView), functions.WithRecord("Employee", "employee_id"))
	functions.RegisterTyped(registry, "getEmployeeChanges", svc.GetEmployeeChanges,
		functions.WithPermission("employee", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "closeEmployeeAccess", svc.CloseEmployeeAccess,
		functions.WithPermission("employee", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employee", Verb: "close_access", IDKey: "employee_id"}))
	// Settings > HR & payroll: anyone in HR reads them; hr:configure
	// (employee:configure, "hr" is its alias) saves them (the work week
	// included, without company edit).
	functions.RegisterTyped(registry, "getHRSettings", svc.GetHRSettings,
		functions.WithPermission("employee", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "updateHRSettings", svc.UpdateHRSettings,
		functions.WithPermission("employee", plugincaps.ActionConfigure))
}
