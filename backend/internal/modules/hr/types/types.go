package types

import (
	"time"
)

type CreateLeaveRequest struct {
	EmployeeID  string    `json:"employee_id"`
	LeaveTypeID string    `json:"leave_type_id"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	Reason      string    `json:"reason"`
}

type ApproveLeaveRequest struct {
	ID string `json:"id"`
}

type RejectLeaveRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// LeavePreviewResponse is what a leave request would book (previewLeaveRequest).
type LeavePreviewResponse struct {
	// Days is the working days (weekend and company holidays excluded).
	Days float64 `json:"days"`
	// WorkingDays repeats Days under the name the request form reads.
	WorkingDays float64 `json:"working_days"`
	// DaysByYear splits Days by calendar year ("2026": 3).
	DaysByYear map[string]float64 `json:"days_by_year"`
	StartDate  string             `json:"start_date"`
	EndDate    string             `json:"end_date"`
	// PaidDays and UnpaidDays split Days by whether the leave policy deducts
	// them from pay.
	PaidDays   float64 `json:"paid_days"`
	UnpaidDays float64 `json:"unpaid_days"`
	// BalanceBefore is what the employee can draw of the leave type over the
	// years the request spans, by its last day; BalanceAfter is that less
	// Days. Both are absent for leave that draws on no balance. Other pending
	// requests are not counted: approval draws them first come, first served.
	BalanceBefore *float64 `json:"balance_before,omitempty"`
	BalanceAfter  *float64 `json:"balance_after,omitempty"`
}

type LeaveReviewDetailsRequest struct {
	IDs []string `json:"ids"`
}

type LeaveReviewDetails struct {
	ID         string `json:"id"`
	Decision   string `json:"decision,omitempty"`
	ApprovalID string `json:"approval_id,omitempty"`
	// Note is who decides the request instead, when the caller may not.
	Note  string            `json:"note,omitempty"`
	Years []LeaveReviewYear `json:"years,omitempty"`
}

type LeaveReviewYear struct {
	Year          int      `json:"year"`
	Days          float64  `json:"days"`
	AvailableDays *float64 `json:"available_days"`
}

// CancelLeaveRequest withdraws a pending request or cancels approved leave
// that has not started; approved days go back to the balance.
type CancelLeaveRequest struct {
	ID string `json:"id"`
}

// AdjustLeaveBalanceRequest changes an employee's leave balance of a leave
// type for a year by Days (negative takes days away), for the reason given.
type AdjustLeaveBalanceRequest struct {
	EmployeeID  string  `json:"employee_id"`
	LeaveTypeID string  `json:"leave_type_id"`
	Year        int     `json:"year"`
	Days        float64 `json:"days"`
	Reason      string  `json:"reason"`
}

// AdjustLeaveBalanceResponse is the balance after an adjustment.
type AdjustLeaveBalanceResponse struct {
	LeaveBalanceID string  `json:"leave_balance_id"`
	AdjustmentID   string  `json:"adjustment_id"`
	Balance        float64 `json:"balance"`
}

// RecordAttendance is an employee's attendance for a day.
type RecordAttendance struct {
	EmployeeID string
	WorkDate   time.Time
	ClockIn    *time.Time
	ClockOut   *time.Time
	Status     string
	Notes      string
	// Source and RegisterID say where the latest of the two times was taken.
	Source     string
	RegisterID string
}

// Where a clock time came from (attendance.clock_in_source, clock_out_source).
const (
	ClockSourceWeb    = "web"
	ClockSourceTill   = "till"
	ClockSourceManual = "manual"
)

type LeaveRequestResponse struct {
	ID          string    `json:"id"`
	EmployeeID  string    `json:"employee_id"`
	LeaveTypeID string    `json:"leave_type_id"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	// Days is the working days the request covers (weekend and company
	// holidays excluded), computed by the server.
	Days   float64 `json:"days"`
	Status string  `json:"status"`
	Reason string  `json:"reason,omitempty"`
	// RejectionReason is the reviewer's note when Status is "rejected".
	RejectionReason string    `json:"rejection_reason,omitempty"`
	ReviewerID      string    `json:"reviewer_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type AttendanceResponse struct {
	ID         string     `json:"id"`
	EmployeeID string     `json:"employee_id"`
	WorkDate   time.Time  `json:"work_date"`
	ClockIn    *time.Time `json:"clock_in,omitempty"`
	ClockOut   *time.Time `json:"clock_out,omitempty"`
	Status     string     `json:"status"`
	Notes      string     `json:"notes,omitempty"`
	// TimesheetLockedID is the submitted or approved timesheet of the day that
	// does not have these hours, so pay does not count them.
	TimesheetLockedID string    `json:"timesheet_locked_id,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func MapLeaveRequest(m *LeaveRequest) *LeaveRequestResponse {
	if m == nil {
		return nil
	}
	return &LeaveRequestResponse{
		ID:          m.ID,
		EmployeeID:  m.EmployeeID,
		LeaveTypeID: m.LeaveTypeID,
		StartDate:   m.StartDate,
		EndDate:     m.EndDate,
		Status:      m.Status,
		Reason:      m.Reason,
		ReviewerID:  m.ApprovedBy,

		RejectionReason: m.RejectionReason,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

func MapAttendance(m *Attendance) *AttendanceResponse {
	if m == nil {
		return nil
	}
	return &AttendanceResponse{
		ID:                m.ID,
		EmployeeID:        m.EmployeeID,
		WorkDate:          m.WorkDate,
		ClockIn:           m.ClockIn,
		ClockOut:          m.ClockOut,
		Status:            m.Status,
		Notes:             m.Notes,
		TimesheetLockedID: m.TimesheetLockedID,
		CreatedAt:         m.CreatedAt,
		UpdatedAt:         m.UpdatedAt,
	}
}

// AttendanceNotOnTimesheetRequest asks for the days in [From, To] whose
// attendance differs from a timesheet that was already sent or approved.
type AttendanceNotOnTimesheetRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// AttendanceNotOnTimesheet is one person's day: what they clocked, what the
// timesheet pays, and what pay items corrected since.
type AttendanceNotOnTimesheet struct {
	AttendanceID    string  `json:"attendance_id"`
	EmployeeID      string  `json:"employee_id"`
	EmployeeName    string  `json:"employee_name"`
	WorkDate        string  `json:"work_date"`
	AttendanceHours float64 `json:"attendance_hours"`
	TimesheetHours  float64 `json:"timesheet_hours"`
	CorrectedHours  float64 `json:"corrected_hours"`
	TimesheetID     string  `json:"timesheet_id"`
	TimesheetName   string  `json:"timesheet_name"`
	TimesheetStatus string  `json:"timesheet_status"`
	// Paid: payroll paid some of the timesheet, so it cannot be reopened and
	// the day is corrected with a pay item.
	Paid bool `json:"paid"`
	// Hourly: the hours decide what the person is paid.
	Hourly bool `json:"hourly"`
}

// AttendanceNotOnTimesheetResponse lists the days, oldest first.
type AttendanceNotOnTimesheetResponse struct {
	Items []AttendanceNotOnTimesheet `json:"items"`
}

// ClockAttendanceRequest clocks the signed-in user's own employee in or out.
// The time is the server's and the work date the company's day.
type ClockAttendanceRequest struct {
	Action string `json:"action"`
}

// MyAttendanceRequest reads the signed-in user's attendance of the company's
// day (or an overnight shift still open from the day before).
type MyAttendanceRequest struct{}

// MyAttendanceResponse is the caller's attendance for the day (nil when none)
// and whether it is still open (clocked in, not out).
type MyAttendanceResponse struct {
	Attendance *AttendanceResponse `json:"attendance"`
	ClockedIn  bool                `json:"clocked_in"`
}

// MyLeaveRequest asks for the caller's own leave: the active leave types they
// can request, their balances for a year (0: this year) and their requests.
type MyLeaveRequest struct {
	Year int `json:"year,omitempty"`
}

// MyLeaveType is a leave type the caller can request.
type MyLeaveType struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	IsPaid      bool    `json:"is_paid"`
	DaysPerYear float64 `json:"days_per_year"`
	// AccrualMethod is none (the allowance up front) or monthly.
	AccrualMethod string `json:"accrual_method"`
}

// MyLeaveBalance is what the caller has left of a leave type in the year:
// Balance of the year's whole entitlement, Available of what is earned by
// today (they differ for a monthly-accruing type).
type MyLeaveBalance struct {
	LeaveTypeID string  `json:"leave_type_id"`
	Year        int     `json:"year"`
	Balance     float64 `json:"balance"`
	UsedDays    float64 `json:"used_days"`
	Available   float64 `json:"available"`
}

// MyLeaveResponse is the caller's self-service leave view.
type MyLeaveResponse struct {
	Year       int                    `json:"year"`
	LeaveTypes []MyLeaveType          `json:"leave_types"`
	Balances   []MyLeaveBalance       `json:"balances"`
	Requests   []LeaveRequestResponse `json:"requests"`
}
