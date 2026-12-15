package hr

import (
	"github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds the HR entities whose writes run HR's own hooks
// and validation. Leave balances and their adjustments stay read-only; balance
// reads carry the days available by today (accrual).
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Employee", svc.Employees())
	binder.Register("Department", svc.Departments())
	binder.Register("LeaveRequest", svc.LeaveRequests())
	binder.Register("Attendance", svc.Attendance())
	binder.Register("TimeLog", svc.TimeLogs())
	binder.Register("CompanyHoliday", svc.CompanyHolidays())
	binder.Register("LeaveBalance", svc.LeaveBalances())
}
