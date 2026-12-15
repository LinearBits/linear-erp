package reports

import (
	"github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Module implements pluginkit.Module for the reports feature. Reports are exposed
// only via the function registry (getTrialBalance, getBalanceSheet, etc.);
// there are no module-specific REST routes.
type Module struct {
	svc service.ReportService
	pluginkit.NoOpMethods
}

// NewModule returns a reports module that registers report functions.
func NewModule(svc service.ReportService) *Module {
	return &Module{
		svc: svc,
	}
}

func init() {
	pluginkit.RegisterModule(reportsManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "reports")
		svc := service.NewService(deps)
		return NewModule(svc)
	})
}

func (m *Module) Name() string { return "reports" }

func (m *Module) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "reports"), m.svc)
}

func (m *Module) RegisterRoutes(r any) {}

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapReportsGeneration, NewReportsGenerationPort(m.svc)),
	)
}
