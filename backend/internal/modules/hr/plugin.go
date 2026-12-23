package hr

import (
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var hrManifest = pluginkit.New("hr").
	Title("HR").
	Description("Human resources: employees, leave requests and attendance.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	// An employment status move carries onto the employee's linked login
	// (a leaver cannot sign in), in the same transaction.
	Uses(pluginkit.Capability(plugincaps.CapUserWrite)).
	// hr.accounts and hr.till_staff serve the employees linked to user
	// accounts to the kernel and the POS till; hr.till_clock clocks them in
	// and out there.
	Provides(pluginkit.Capability(plugincaps.CapHRLookup), pluginkit.Capability(plugincaps.CapHRCalendar),
		pluginkit.Capability(plugincaps.CapHRAttendance), pluginkit.Capability(plugincaps.CapHRLeaving),
		pluginkit.Capability(plugincaps.CapHRAccounts), pluginkit.Capability(plugincaps.CapHRTillStaff),
		pluginkit.Capability(plugincaps.CapHRTillClock)).
	// configure is Settings > HR & payroll (updateHRSettings).
	PermSet("employee", "view", "create", "edit", "delete", "configure").
	// Pay, bank and government-id fields of employees (view to read them on
	// others' records, edit to set them).
	Perm("employeecompensation", "view", "edit").
	// Employees' documents: everyone on staff keeps their own (see
	// authcore's ownRecordsOnly); approve is checking them and handling other
	// people's, contracts included.
	PermSet("employeedocument", "view", "create", "edit", "delete", "approve").
	PermSet("employmentcontract", "view", "create", "edit", "delete").
	// Reading review details and deciding a report's leave.
	Perm("leaverequest", "view", "approve").
	// Archived (only once terminated or resigned, see employeeArchivable):
	// off lists and pickers; payroll still pays them up to their
	// termination_date, and history keeps the record.
	EntityWithListPolicy("employee", "employees", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{"email", "department_id", "user_id", "employment_status", "manager_id", "termination_date"}, []string{"full_name", "termination_date"}).
	WithEntityLifecycle(nil, "active", []string{"full_name"}).
	Entity("department", "departments").
	WithEntityLifecycle(nil, "", []string{"name"}).
	// Leave requests are written only by the create/approve/reject/cancel
	// functions (scope, overlap, balance and no-self-approval checks).
	EntityWithRestrictedFieldsAndListPolicy("leaverequest", "leave_requests", pluginkit.FlagStandardIsolation, []string{"status", "approved_by", "approved_at"}, []string{"employee_id", "start_date", "end_date"}, []string{"start_date", "end_date"}).
	WithEntityLifecycle([]string{"pending", "approved", "rejected", "cancelled"}, "pending", nil,
		pluginkit.StatusTransition{From: "pending", To: "approved"},
		pluginkit.StatusTransition{From: "pending", To: "rejected"},
		pluginkit.StatusTransition{From: "pending", To: "cancelled"},
		pluginkit.StatusTransition{From: "approved", To: "cancelled"},
	).
	WithEntityReadOnly().
	// Where a clock time came from is the server's to say.
	EntityWithRestrictedFieldsAndListPolicy("attendance", "attendance", pluginkit.FlagStandardIsolation,
		[]string{"clock_in_source", "clock_in_register_id", "clock_out_source", "clock_out_register_id"},
		[]string{"employee_id", "work_date", "clock_in_source", "clock_out_source"}, []string{"work_date"}).
	// Balances move through leave approval/cancellation and HR adjustments
	// (adjustLeaveBalance), each adjustment recorded with its reason.
	EntityWithListPolicy("leavebalance", "leave_balances", pluginkit.FlagStandardIsolation, []string{"year", "employee_id", "leave_type_id"}, []string{"year"}).
	WithEntityReadOnly().
	EntityWithListPolicy("leavebalanceadjustment", "leave_balance_adjustments", pluginkit.FlagStandardIsolation, []string{"leave_balance_id", "employee_id"}, []string{"created_at"}).
	WithEntityReadOnly().
	// Company public holidays: not working days for leave or unpaid-leave pay.
	EntityWithListPolicy("companyholiday", "company_holidays", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable, []string{"holiday_date", "repeats_yearly"}, []string{"holiday_date", "name"}).
	WithEntityLifecycle(nil, "", []string{"name", "holiday_date"}).
	// time_logs has no user_id: a filter on a missing column is dropped, and
	// the list would return everyone's logs. Left out, such a filter is a 400.
	EntityWithListPolicy("timelog", "time_logs", pluginkit.FlagStandardIsolation, []string{"task_id", "employee_id"}, []string{"log_date"}).
	// A leave type is paid or unpaid and grants a number of days. A save cannot invent a status.
	EntityWithListPolicy("leavetype", "leave_types", pluginkit.FlagStandardIsolation, []string{"is_active", "is_paid"}, []string{"days_per_year"}).
	// verifyEmployeeDocument and rejectEmployeeDocument check a document.
	EntityWithRestrictedFieldsAndListPolicy(types.EntityEmployeeDocument, "employee_documents", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable,
		[]string{"status", "verified_by_id", "verified_at", "rejection_reason"},
		[]string{"employee_id", "doc_type", "status", "expires_on"}, []string{"expires_on", "issued_on"}).
	WithEntityLifecycle([]string{"pending", "verified", "rejected"}, "pending", []string{"employee_id", "doc_type"},
		pluginkit.StatusTransition{From: "pending", To: "verified"},
		pluginkit.StatusTransition{From: "pending", To: "rejected"},
		pluginkit.StatusTransition{From: "rejected", To: "verified"},
		pluginkit.StatusTransition{From: "verified", To: "rejected"},
		pluginkit.StatusTransition{From: "rejected", To: "pending"},
		pluginkit.StatusTransition{From: "verified", To: "pending"},
	).
	EntityWithListPolicy(types.EntityEmploymentContract, "employment_contracts", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable,
		[]string{"employee_id", "contract_type", "ends_on"}, []string{"starts_on", "ends_on"}).
	WithEntityLifecycle(nil, "", []string{"employee_id", "starts_on"}).
	Functions(
		"verifyEmployeeDocument",
		"rejectEmployeeDocument",
		"getStaffDatesComingUp",
		"createLeaveRequest",
		"approveLeaveRequest",
		"rejectLeaveRequest",
		"cancelLeaveRequest",
		"previewLeaveRequest",
		"getLeaveReviewDetails",
		"getMyLeave",
		"adjustLeaveBalance",
		"clockAttendance",
		"getMyAttendance",
		"getAttendanceNotOnTimesheet",
		"getMyEmployeeProfile",
		"updateMyEmployeeProfile",
		"changeEmployeePay",
		"changeEmployeeJob",
		"cancelEmployeeChange",
		"getEmployeeChanges",
		"closeEmployeeAccess",
		"getHRSettings",
		"updateHRSettings",
	).
	Subscribes("company.provisioned").
	PersonalData(personalData...).
	Build()

func (m *HRModule) Manifest() pluginkit.Manifest { return hrManifest }

var _ pluginkit.Plugin = (*HRModule)(nil)
