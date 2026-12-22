package payroll

import (
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct {
	pluginkit.Plugin
	payslips plugincaps.PayrollPayslipsPort
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := payrolltypes.PluginSpec()
	svc := payrollservice.New(deps)
	m := &Module{
		Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
			Configurers: map[string]entityplugin.EntityConfigMutator{
				payrolltypes.EntityPayrollRun: payrollservice.LockCalculatedPayrollDocument(
					"payroll runs change only through process, approve, cancel, pay or reverse",
				),
				payrolltypes.EntityPayslip: payrollservice.LockCalculatedPayrollDocument(
					"a payslip's amounts change only through payroll",
				),
				payrolltypes.EntityPayslipLine: payrollservice.LockCalculatedPayrollDocument(
					"a payslip line's amounts change only through payroll",
				),
				payrolltypes.EntityPayrollLiability: payrollservice.LockCalculatedPayrollDocument(
					"a payroll liability changes only through payroll",
				),
				payrolltypes.EntityPayrollRemittance: payrollservice.LockCalculatedPayrollDocument(
					"a remittance is recorded by payroll",
				),
				payrolltypes.EntityPayrollPayment: payrollservice.LockCalculatedPayrollDocument(
					"a payment is recorded by payroll",
				),
				payrolltypes.EntityPayrollLeaveDay: payrollservice.LockCalculatedPayrollDocument(
					"an unpaid-leave day changes only through payroll",
				),
				payrolltypes.EntityPayrollPaidDay: payrollservice.LockCalculatedPayrollDocument(
					"a paid day off changes only through payroll",
				),
				payrolltypes.EntitySalaryComponent:         svc.SalaryComponentConfig(),
				payrolltypes.EntityEmployeeSalaryComponent: svc.SalaryAssignmentConfig(),
				payrolltypes.EntityPayrollPayItem:          svc.PayItemConfig(),
				payrolltypes.EntityEmployeeLoan:            svc.LoanConfig(),
				payrolltypes.EntityEmployeeLoanEntry: payrollservice.LockCalculatedPayrollDocument(
					"a loan's history is recorded by payroll",
				),
				payrolltypes.EntityPayrollTaxBracket: entityplugin.WithCreateUpdateNormalizers(
					payrollservice.NormalizePayrollTaxBracketCreate,
					payrollservice.NormalizePayrollTaxBracketUpdate,
				),
			},
			Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
				payrollservice.RegisterFunctions(registry, svc, NewPayrollRunPort(deps))
			}),
			Subscribers: registerSubscribers(svc, deps.CRUD),
		}),
		payslips: NewPayslipRecipientsPort(deps.DB),
	}
	return m
}

// RegisterCapabilities publishes payroll.payslips.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapPayrollPayslips, m.payslips),
	)
}

var _ pluginkit.Plugin = (*Module)(nil)
