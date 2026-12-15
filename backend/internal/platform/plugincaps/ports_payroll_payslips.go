package plugincaps

import (
	"context"
	"time"
)

// CapPayrollPayslips lets other suites learn who a payroll run paid.
const CapPayrollPayslips = "payroll.payslips"

// PayslipRecipient is a payslip of a run and the account of its employee.
type PayslipRecipient struct {
	PayslipID   string
	UserID      string
	PeriodStart time.Time
	PeriodEnd   time.Time
}

// PayrollPayslipsPort is provided by payroll.
type PayrollPayslipsPort interface {
	// PayslipRecipients returns the live payslips of a company's payroll run
	// whose employee has a user account.
	PayslipRecipients(ctx context.Context, companyID, payrollRunID string) ([]PayslipRecipient, error)
}
