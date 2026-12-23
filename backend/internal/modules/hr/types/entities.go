package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Department struct {
	store.BaseModel
	Code               string  `json:"code"                 db:"code"`
	Name               string  `json:"name"                 db:"name"`
	Description        string  `json:"description"          db:"description"`
	ParentDepartmentID string  `json:"parent_department_id" db:"parent_department_id"`
	ManagerID          string  `json:"manager_id"           db:"manager_id"`
	CostCenter         string  `json:"cost_center"          db:"cost_center"`
	Budget             float64 `json:"budget"               db:"budget"`
	IsActive           bool    `json:"is_active"            db:"is_active"`
}

type LeaveType struct {
	store.BaseModel
	Name        string `json:"name"        db:"name"`
	Description string `json:"description" db:"description"`
	IsPaid      bool   `json:"is_paid"     db:"is_paid"`
	IsActive    bool   `json:"is_active"   db:"is_active"`
}

type LeaveRequest struct {
	store.BaseModel
	EmployeeID  string     `json:"employee_id"           db:"employee_id"`
	LeaveTypeID string     `json:"leave_type_id"         db:"leave_type_id"`
	StartDate   time.Time  `json:"start_date"            db:"start_date"`
	EndDate     time.Time  `json:"end_date"              db:"end_date"`
	Status      string     `json:"status"                db:"status"`
	Reason      string     `json:"reason"                db:"reason"`
	ApprovedBy  string     `json:"approved_by"           db:"approved_by"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty" db:"approved_at"`
	// RejectionReason is the reviewer's note; Reason stays the employee's own.
	RejectionReason string `json:"rejection_reason,omitempty" db:"rejection_reason"`
}

type Attendance struct {
	store.BaseModel
	EmployeeID string     `json:"employee_id"         db:"employee_id"`
	WorkDate   time.Time  `json:"work_date"           db:"work_date"`
	ClockIn    *time.Time `json:"clock_in,omitempty"  db:"clock_in"`
	ClockOut   *time.Time `json:"clock_out,omitempty" db:"clock_out"`
	Status     string     `json:"status"              db:"status"`
	Notes      string     `json:"notes"               db:"notes"`

	ClockInSource      string `json:"clock_in_source,omitempty"       db:"clock_in_source"`
	ClockInRegisterID  string `json:"clock_in_register_id,omitempty"  db:"clock_in_register_id"`
	ClockOutSource     string `json:"clock_out_source,omitempty"      db:"clock_out_source"`
	ClockOutRegisterID string `json:"clock_out_register_id,omitempty" db:"clock_out_register_id"`
	// TimesheetLockedID is the submitted or approved timesheet of the day that
	// does not have these hours; empty when the timesheet agrees.
	TimesheetLockedID string `json:"timesheet_locked_id" db:"timesheet_locked_id"`
}
