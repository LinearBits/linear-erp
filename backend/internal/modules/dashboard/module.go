package dashboard

import (
	dashboardservice "github.com/LinearBits/linear-erp/internal/modules/dashboard/service"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type DashboardModule struct {
	pluginkit.NoOpMethods
	deps pluginkit.ServiceDeps
	svc  types.Service
	cfg  types.ConfigService
	// reports runs ad hoc reports over the report datasets.
	reports types.ReportService
}

// NewModule returns the dashboard module: the dashboard figures and the
// designer's templates and widget instances, all served by its functions.
func NewModule(deps pluginkit.ServiceDeps, svc types.Service, cfg types.ConfigService) *DashboardModule {
	return &DashboardModule{deps: deps, svc: svc, cfg: cfg, reports: dashboardservice.NewReportService(deps)}
}

func init() {
	pluginkit.RegisterModule(dashboardManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		dashSvc := dashboardservice.NewService(deps)
		dashConfigSvc := dashboardservice.NewConfigService(deps, dashSvc)
		return NewModule(deps, dashSvc, dashConfigSvc)
	})
}

func (m *DashboardModule) Name() string { return "dashboard" }

func (m *DashboardModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "dashboard")
	RegisterFunctions(reg, m.svc, m.cfg)
	RegisterReportFunctions(reg, m.reports)
}

// RegisterRoutes mounts nothing: the dashboard is served by its functions and
// the generic entity API.
func (m *DashboardModule) RegisterRoutes(any) {}
