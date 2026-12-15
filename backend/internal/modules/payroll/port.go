package payroll

import (
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// NewPayrollRunPort is the capability adapter for payroll run lifecycle.
// Approve, pay, cancel, reverse, remit, and the bank file are implemented in service.
func NewPayrollRunPort(deps pluginkit.ServiceDeps) payrollservice.RunActions {
	return payrollservice.NewPayrollRunPort(deps)
}
