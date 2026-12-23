package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service defines the HR-module contract for employees, leave and attendance
// (payroll is the payroll module's).
type Service interface {
	crud.Service
	Employees() crud.Service
	Departments() crud.Service
	LeaveRequests() crud.Service
	Attendance() crud.Service
	TimeLogs() crud.Service
	CompanyHolidays() crud.Service
	LeaveBalances() crud.Service

	CreateLeaveRequest(ctx context.Context, req types.CreateLeaveRequest) (*types.LeaveRequestResponse, error)
	PreviewLeaveRequest(ctx context.Context, req types.CreateLeaveRequest) (*types.LeavePreviewResponse, error)
	GetLeaveReviewDetails(ctx context.Context, req types.LeaveReviewDetailsRequest) ([]types.LeaveReviewDetails, error)
	ApproveLeaveRequest(ctx context.Context, req types.ApproveLeaveRequest) (*types.LeaveRequestResponse, error)
	RejectLeaveRequest(ctx context.Context, req types.RejectLeaveRequest) (*types.LeaveRequestResponse, error)
	CancelLeaveRequest(ctx context.Context, req types.CancelLeaveRequest) (*types.LeaveRequestResponse, error)
	AdjustLeaveBalance(ctx context.Context, req types.AdjustLeaveBalanceRequest) (*types.AdjustLeaveBalanceResponse, error)
	ClockAttendance(ctx context.Context, req types.ClockAttendanceRequest) (*types.AttendanceResponse, error)
	GetMyAttendance(ctx context.Context, req types.MyAttendanceRequest) (*types.MyAttendanceResponse, error)
	GetAttendanceNotOnTimesheet(ctx context.Context, req types.AttendanceNotOnTimesheetRequest) (*types.AttendanceNotOnTimesheetResponse, error)
	GetMyEmployeeProfile(ctx context.Context, req types.GetMyEmployeeProfileRequest) (*types.MyEmployeeProfileResponse, error)
	ChangeEmployeePay(ctx context.Context, req types.ChangeEmployeePayRequest) (*types.EmployeeChange, error)
	ChangeEmployeeJob(ctx context.Context, req types.ChangeEmployeeJobRequest) (*types.EmployeeChange, error)
	CancelEmployeeChange(ctx context.Context, req types.CancelEmployeeChangeRequest) (*types.EmployeeChange, error)
	GetEmployeeChanges(ctx context.Context, req types.EmployeeRequest) (*types.EmployeeChangesResponse, error)
	CloseEmployeeAccess(ctx context.Context, req types.EmployeeRequest) (*types.EmployeeAccessClosed, error)
	UpdateMyEmployeeProfile(ctx context.Context, req types.UpdateMyEmployeeProfileRequest) (*types.MyEmployeeProfile, error)
	GetMyLeave(ctx context.Context, req types.MyLeaveRequest) (*types.MyLeaveResponse, error)
	GetHRSettings(ctx context.Context, req types.GetHRSettingsRequest) (*types.HRSettings, error)
	UpdateHRSettings(ctx context.Context, req types.UpdateHRSettingsRequest) (*types.HRSettings, error)
}

type DefaultService struct {
	*crud.CompositeService
	employees     *crud.BaseService[types.Employee]
	departments   *crud.BaseService[types.Department]
	leaveRequests *crud.BaseService[types.LeaveRequest]
	attendance    *crud.BaseService[types.Attendance]
	timeLogs      *crud.CompositeService
	holidays      *crud.CompositeService
	deps          pluginkit.ServiceDeps
}

func (s *DefaultService) authorizationPort() plugincaps.AuthorizationPort {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry)
}

func NewService(deps pluginkit.ServiceDeps) Service {
	// svc is assigned below; the hooks only run after NewService returns.
	var svc *DefaultService
	employeeCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:   "Employee",
		Module:       "hr",
		EventCreated: events.EmployeeHired,
		StatusField:  "employment_status",
		// Leaving the company either way ends the employee's future work
		// (e.g. scheduling cancels their future shifts).
		StatusEvents: map[string]events.Type{
			"terminated": events.EmployeeTerminated,
			"resigned":   events.EmployeeTerminated,
		},
		// A work email is optional (staff without a login have none) and, when
		// set, unique per company (normalizeEmployee).
		Validators: crud.RequireFields("full_name"),
		// The platform's default search fields (name, title, code) are not employee columns.
		SearchFields:   []string{"full_name", "first_name", "last_name", "email", "employee_number", "job_title", "id"},
		EnableRevision: true,
		NormalizeCreate: func(ctx context.Context, data map[string]any) error {
			if err := svc.guardCompensationWrite(ctx, data, false); err != nil {
				return err
			}
			if err := svc.guardPOSRoleWrite(ctx, "", data); err != nil {
				return err
			}
			if err := svc.refuseArchivedManager(ctx, "", data); err != nil {
				return err
			}
			if err := normalizeEmployee(data, false); err != nil {
				return err
			}
			if err := svc.fillTerminationDate(ctx, "", data); err != nil {
				return err
			}
			if err := svc.deferLeaving(ctx, "", data); err != nil {
				return err
			}
			dropLeaverTillCredentials(data)
			svc.fillHireDate(ctx, data)
			if err := svc.fillEmployeeNumber(ctx, data); err != nil {
				return err
			}
			return employeeBeforeCreate(ctx, data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := personaldata.RefuseErased(ctx, deps.CRUD, "Employee", id); err != nil {
				return err
			}
			if err := svc.guardCompensationWrite(ctx, data, true); err != nil {
				return err
			}
			if hasKey(data, "employment_status") || hasKey(data, "hire_date") || hasKey(data, "termination_date") || hasKey(data, "archived") {
				if err := lockKey(ctx, leaveRequestLockKey(id)); err != nil {
					return err
				}
			}
			if err := svc.guardPOSRoleWrite(ctx, id, data); err != nil {
				return err
			}
			if err := svc.guardEmployeeManager(ctx, id, data); err != nil {
				return err
			}
			if err := svc.refuseArchivedManager(ctx, id, data); err != nil {
				return err
			}
			if err := employeeBeforeUpdate(ctx, id, data); err != nil {
				return err
			}
			if err := svc.refuseOwnPayEdit(ctx, id, data); err != nil {
				return err
			}
			if err := svc.restartRehiredEmployment(ctx, id, data); err != nil {
				return err
			}
			if err := svc.fillTerminationDate(ctx, id, data); err != nil {
				return err
			}
			if err := svc.deferLeaving(ctx, id, data); err != nil {
				return err
			}
			dropLeaverTillCredentials(data)
			if err := svc.recordFieldEdits(ctx, id, data); err != nil {
				return err
			}
			if err := svc.dropChangesOfLeaver(ctx, id, data); err != nil {
				return err
			}
			return svc.syncLoginOnStatusMove(ctx, id, data)
		},
		AfterLifecycle: func(ctx context.Context, id string, action string, row map[string]any) error {
			if action != crud.LifecycleArchive {
				return personaldata.RefuseErased(ctx, deps.CRUD, "Employee", id)
			}
			return employeeArchivable(row)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := archivedEmployeeStaysLeaver(data); err != nil {
				return err
			}
			if err := normalizeEmployee(data, false); err != nil {
				return err
			}
			if err := svc.refuseSettledDates(ctx, id, data); err != nil {
				return err
			}
			return svc.publishLastDayMoved(ctx, id, data)
		},
	}, deps)

	leaveCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:     "LeaveRequest",
		Module:         "hr",
		Validators:     crud.RequireFields("employee_id", "status"),
		EnableRevision: true,
		// The decisions (ApproveLeaveRequest, RejectLeaveRequest,
		// CancelLeaveRequest) update the row through this service.
		EventCreated: events.LeaveRequested,
		StatusEvents: map[string]events.Type{
			"approved":  events.LeaveApproved,
			"rejected":  events.LeaveRejected,
			"cancelled": events.LeaveCancelled,
		},
		EventPayload: func(ctx context.Context, payload map[string]any) {
			svc.leaveEventNames(ctx, payload)
		},
	}, deps)

	// Attendance writes keep the employee's timesheet in step, in the same
	// transaction: attendance and hourly pay never disagree.
	attendCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "Attendance",
		Module:     "hr",
		Validators: crud.RequireFields("employee_id", "work_date"),
		// An edited clock time changes pay: each edit keeps the record as it was.
		EnableRevision: true,
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			if err := svc.attendanceWriteHook(ctx, data); err != nil {
				return err
			}
			markManualClock(data, nil)
			if err := lockAttendance(ctx, conv.AsString(data["employee_id"])); err != nil {
				return err
			}
			if err := svc.checkAttendanceSpan(ctx, "", data); err != nil {
				return err
			}
			return svc.stampTimesheetLock(ctx, nil, data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.lockAttendanceUpdate(ctx, id, data)
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := svc.attendanceWriteHook(ctx, data); err != nil {
				return err
			}
			if err := svc.checkAttendanceSpan(ctx, id, data); err != nil {
				return err
			}
			return svc.releaseMovedAttendanceTimesheet(ctx, id, data)
		},
		AfterCreate: func(ctx context.Context, data map[string]any) error {
			return svc.syncAttendanceTimesheetByID(ctx, conv.AsString(data["id"]))
		},
		AfterUpdate: func(ctx context.Context, id string, _ map[string]any) error {
			return svc.syncAttendanceTimesheetByID(ctx, id)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc.releaseAttendanceTimesheetByID(ctx, id)
		},
	}, deps)

	deptCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:     "Department",
		Module:         "hr",
		Validators:     crud.RequireFields("name"),
		EnableRevision: true,
		NormalizeCreate: func(_ context.Context, data map[string]any) error {
			return normalizeDepartment(data, true)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := normalizeDepartment(data, false); err != nil {
				return err
			}
			return svc.guardDepartmentParent(ctx, id, data)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			return svc.refuseDeletingStaffedDepartment(ctx, id)
		},
	}, deps)

	// Normalize hooks, not Before hooks: they see the payload itself, so the
	// fields normalizeTimeLog drops from an update are not written.
	timeLogCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "TimeLog",
		Module:     "hr",
		NormalizeCreate: func(_ context.Context, data map[string]any) error {
			return normalizeTimeLog(data, true)
		},
		NormalizeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			return normalizeTimeLog(data, false)
		},
	}, deps)

	holidayCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName: "CompanyHoliday",
		Module:     "hr",
		BeforeCreate: func(_ context.Context, data map[string]any) error {
			return normalizeCompanyHoliday(data, true)
		},
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			return normalizeCompanyHoliday(data, false)
		},
	}, deps)

	svc = &DefaultService{
		CompositeService: employeeCS,
		employees:        crud.NewBaseService[types.Employee](employeeCS),
		departments:      crud.NewBaseService[types.Department](deptCS),
		leaveRequests:    crud.NewBaseService[types.LeaveRequest](leaveCS),
		attendance:       crud.NewBaseService[types.Attendance](attendCS),
		timeLogs:         timeLogCS,
		holidays:         holidayCS,
		deps:             deps,
	}
	svc.registerLeaveApprovalOutcome()

	return svc
}

func (s *DefaultService) Employees() crud.Service {
	return s.employees
}

func (s *DefaultService) Departments() crud.Service {
	return s.departments
}

func (s *DefaultService) LeaveRequests() crud.Service {
	return s.leaveRequests
}

func (s *DefaultService) Attendance() crud.Service {
	return s.attendance
}

func (s *DefaultService) TimeLogs() crud.Service {
	return s.timeLogs
}

func (s *DefaultService) CompanyHolidays() crud.Service {
	return s.holidays
}
