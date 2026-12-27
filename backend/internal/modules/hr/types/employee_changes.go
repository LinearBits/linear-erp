package types

import "time"

// Kinds of a change of an employee's record that is kept with its date.
const (
	EmployeeChangePay = "pay"
	EmployeeChangeJob = "job"
)

// Where a change comes from: made for a date, or a correction typed into the
// employee's record.
const (
	EmployeeChangeDated = "dated"
	EmployeeChangeEdit  = "edit"
)

// States of a change.
const (
	EmployeeChangeScheduled = "scheduled"
	EmployeeChangeApplied   = "applied"
	EmployeeChangeCancelled = "cancelled"
)

// UnmarkedLastDayDays is how long a last working day that nobody marked as a
// departure (leaving_status) still ends the employment by itself.
const UnmarkedLastDayDays = 7

// EmployeeRequest names one employee.
type EmployeeRequest struct {
	EmployeeID string `json:"employee_id"`
}

// EmployeeAccessClosed is an employee whose employment was ended before their
// last working day.
type EmployeeAccessClosed struct {
	EmployeeID       string `json:"employee_id"`
	EmploymentStatus string `json:"employment_status"`
}

// ChangeEmployeePayRequest sets what an employee is paid from a day on. A field
// left out keeps its value.
type ChangeEmployeePayRequest struct {
	EmployeeID string `json:"employee_id"`
	// EffectiveFrom is the first day (YYYY-MM-DD) of the new pay.
	EffectiveFrom string   `json:"effective_from"`
	Salary        *float64 `json:"salary,omitempty"`
	SalaryType    *string  `json:"salary_type,omitempty"`
	HourlyRate    *float64 `json:"hourly_rate,omitempty"`
	Reason        string   `json:"reason"`
}

// ChangeEmployeeJobRequest moves an employee to another job from a day on. A
// field left out keeps its value; an empty department or manager clears it.
type ChangeEmployeeJobRequest struct {
	EmployeeID     string  `json:"employee_id"`
	EffectiveFrom  string  `json:"effective_from"`
	JobTitle       *string `json:"job_title,omitempty"`
	DepartmentID   *string `json:"department_id,omitempty"`
	ManagerID      *string `json:"manager_id,omitempty"`
	EmploymentType *string `json:"employment_type,omitempty"`
	Reason         string  `json:"reason"`
}

// CancelEmployeeChangeRequest withdraws a change that has not taken effect. A
// request that names the employee as well lets a company's own rule on it read
// their record.
type CancelEmployeeChangeRequest struct {
	ID         string `json:"id"`
	EmployeeID string `json:"employee_id,omitempty"`
}

// EmployeeChange is one change of an employee's pay or job.
type EmployeeChange struct {
	ID            string `json:"id"`
	EmployeeID    string `json:"employee_id"`
	Kind          string `json:"kind"`
	Source        string `json:"source"`
	EffectiveFrom string `json:"effective_from"`
	// Changes are the new values by field of the employee, Previous the ones
	// they replaced (once it took effect).
	Changes  map[string]any `json:"changes"`
	Previous map[string]any `json:"previous,omitempty"`
	Reason   string         `json:"reason,omitempty"`
	Status   string         `json:"status"`
	// Problem says why a change whose day has come could not be applied yet.
	Problem       string     `json:"problem,omitempty"`
	AppliedAt     *time.Time `json:"applied_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name,omitempty"`
}

// EmployeeChangesResponse is the pay and job history of an employee, the
// latest day first.
type EmployeeChangesResponse struct {
	Changes []EmployeeChange `json:"changes"`
	// PayHidden is set when the caller may not see this person's pay: their pay
	// changes are left out.
	PayHidden bool `json:"pay_hidden"`
	// OwnPay is set when this is the caller's own record and somebody else
	// changes their pay.
	OwnPay bool `json:"own_pay"`
	// Names of the departments and managers the changes mention, by id.
	Names map[string]string `json:"names"`
}
