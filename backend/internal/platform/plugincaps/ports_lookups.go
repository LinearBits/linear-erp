package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// pos.lookup
// ---------------------------------------------------------------------------

// POSLookupPort provides cross-domain access to POS data.
type POSLookupPort interface {
	IncrementSessionTotals(ctx context.Context, tenantID, companyID, sessionID string, total float64, count int, cashDelta, cardDelta, mobileDelta float64) error
	// AuthorizeSaleSession locks the session a sale or return is rung on and
	// checks the caller may ring it there: its own cashier or a POS admin, on
	// an open session, or on a force-closed one for an offline sale or return
	// queued while it was open.
	AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (SaleSession, error)
	AdjustSessionTotalsForVoid(ctx context.Context, tenantID, companyID, sessionID string, saleTotal, cashDelta, cardDelta, mobileDelta float64) error
	// AddSessionRefund adds a return refunded on an open session to its
	// total_refunds.
	AddSessionRefund(ctx context.Context, tenantID, companyID, sessionID string, amount float64) error
	// GetRegister returns a register row scoped to the request tenant/company.
	GetRegister(ctx context.Context, registerID string) (map[string]any, error)
	// IncrementRegisterBalance adds delta to the register drawer. Used for late
	// (offline) cash sales whose closed session totals must stay frozen.
	IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error
}

// SaleSession is the cashier session a sale or return is rung on. Late marks
// a closed session taking an offline sale or return queued before it closed.
type SaleSession struct {
	ID          string
	RegisterID  string
	CashierID   string
	CashierName string
	OpenedAt    time.Time
	Late        bool
	// QueuedAt is the client's queued_at when the server accepts it: within
	// the session's open hours and not after the request arrived. Nil for an
	// online request or a claim outside those bounds.
	QueuedAt *time.Time
}

// ---------------------------------------------------------------------------
// system.lookup
// ---------------------------------------------------------------------------

// SystemLookupPort provides cross-domain access to System configurations.
type SystemLookupPort interface {
	GetCompany(ctx context.Context, tenantID, companyID string) (map[string]any, error)
	GetTenant(ctx context.Context, tenantID string) (map[string]any, error)
	GetTenantByHosts(ctx context.Context, hosts []string) (map[string]any, error)
	ListTenants(ctx context.Context, limit, offset int32) ([]map[string]any, int64, error)
	ListCompanies(ctx context.Context, tenantID string, limit, offset int32) ([]map[string]any, int64, error)
}

// ---------------------------------------------------------------------------
// hr.lookup
// ---------------------------------------------------------------------------

// HRLookupPort provides cross-domain access to HR/Employee data.
type HRLookupPort interface {
	GetEmployee(ctx context.Context, tenantID, companyID, employeeID string) (map[string]any, error)
	// FindEmployeeByUser returns the employee profile linked to a user within tenant/company scope.
	FindEmployeeByUser(ctx context.Context, tenantID, companyID, userID string) (map[string]any, error)
	ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// ---------------------------------------------------------------------------
// hr.calendar
// ---------------------------------------------------------------------------

// WorkCalendar is a company's non-working days: its weekend and its public
// holidays (dates at midnight UTC).
type WorkCalendar struct {
	Weekend  map[time.Weekday]bool
	Holidays map[time.Time]bool
}

// IsWorkingDay reports whether d is neither a weekend day nor a holiday.
func (c WorkCalendar) IsWorkingDay(d time.Time) bool {
	return !c.Weekend[d.Weekday()] && !c.Holidays[time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)]
}

// WeekStart is the first day of d's week: the working day after the weekly
// days off (Sunday after Friday and Saturday), or Monday when there are none.
func (c WorkCalendar) WeekStart(d time.Time) time.Time {
	first := time.Monday
	for day := time.Sunday; day <= time.Saturday; day++ {
		if !c.Weekend[day] && c.Weekend[(day+6)%7] {
			first = day
			break
		}
	}
	return d.AddDate(0, 0, -(int(d.Weekday()-first)+7)%7)
}

// HRCalendarPort gives other modules (payroll) HR's company work calendar,
// so unpaid leave is counted on the same working days leave is charged on.
type HRCalendarPort interface {
	CompanyWorkCalendar(ctx context.Context, tenantID, companyID string, from, to time.Time) (WorkCalendar, error)
	// CompanyPayPeriod is the company's pay period (Settings > HR & payroll)
	// containing day, inclusive.
	CompanyPayPeriod(ctx context.Context, tenantID, companyID string, day time.Time) (start, end time.Time, err error)
}

// HRAttendancePort lets timesheets bring a timesheet that takes entries again
// (sent back or reopened) up to date with the attendance recorded while it was
// locked. It runs in the caller's transaction.
type HRAttendancePort interface {
	SyncTimesheetAttendance(ctx context.Context, timesheetID string) error
}

// LeavePayout is unused leave somebody who leaves is paid for: days of a leave
// type out of a year's balance.
type LeavePayout struct {
	LeaveTypeID   string
	LeaveTypeName string
	Year          int
	Days          float64
}

// HRLeavingPort gives payroll the unused leave of somebody who leaves. The
// caller has checked who may settle it; both run in the caller's transaction.
type HRLeavingPort interface {
	// LeaveToPayOut is the leave paid out to an employee whose last day is
	// lastDay, by what each leave type says about leavers.
	LeaveToPayOut(ctx context.Context, employeeID string, lastDay time.Time) ([]LeavePayout, error)
	// MoveLeavePayout takes paid out days off the balance, or puts them back
	// when the settlement is cancelled, with the reason on record.
	MoveLeavePayout(ctx context.Context, employeeID string, payout LeavePayout, back bool, reason string) error
}

// CommissionDue is the approved commission payroll is to pay an employee: what
// their entries add up to, when the last one was earned, and who approved it.
type CommissionDue struct {
	EmployeeID string
	Amount     float64
	EarnedOn   time.Time
	ApprovedBy string
	ApprovedAt time.Time
}

// CommissionPayrollPort lets payroll pay approved commission. An entry a pay
// item holds is paid by its payslip alone. Payroll has checked who may run, pay
// and correct payroll; every method runs in the caller's transaction.
type CommissionPayrollPort interface {
	// ClaimCommission gathers what each of the employees is owed of what they
	// earned up to a day, has write make a pay item of it, and puts the entries
	// on that item. Somebody whose entries add up to nothing, or less, waits.
	ClaimCommission(ctx context.Context, employeeIDs []string, upTo time.Time, write func(context.Context, CommissionDue) (payItemID string, err error)) error
	// SettleCommission marks the entries of pay items paid by a payroll run, and
	// UnsettleCommission owed again when that payment came back.
	SettleCommission(ctx context.Context, payItemIDs []string, runNumber string) error
	UnsettleCommission(ctx context.Context, payItemIDs []string) error
	// ReleaseCommission takes the entries off a pay item that was cancelled.
	ReleaseCommission(ctx context.Context, payItemID string) error
	// CommissionOwed is an employee's approved commission not paid yet.
	CommissionOwed(ctx context.Context, employeeID string) (float64, error)
}

// ---------------------------------------------------------------------------
// sales.loyalty
// ---------------------------------------------------------------------------
