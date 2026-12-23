package reports

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/schedules"
	"github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Module implements pluginkit.Module for the reports feature. Reports are exposed
// only via the function registry (getTrialBalance, getBalanceSheet, etc.);
// there are no module-specific REST routes.
type Module struct {
	svc service.ReportService
	pluginkit.NoOpMethods
	deps      pluginkit.ServiceDeps
	schedules *schedules.Service
	// functions is the host's function registry: a scheduled report is read
	// through the function its page reads.
	functions atomic.Pointer[functions.Registry]
}

// NewModule returns a reports module that registers report functions.
func NewModule(deps pluginkit.ServiceDeps, svc service.ReportService) *Module {
	m := &Module{svc: svc, deps: deps}
	m.schedules = schedules.New(deps, m.functions.Load)
	return m
}

func init() {
	pluginkit.RegisterModule(reportsManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "reports")
		svc := service.NewService(deps)
		return NewModule(deps, svc)
	})
}

func (m *Module) Name() string { return "reports" }

func (m *Module) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "reports")
	m.functions.Store(reg)
	service.RegisterFunctions(reg, m.svc)
	schedules.RegisterFunctions(reg, m.schedules)
}

// SendDueSchedules sends the scheduled reports that are due.
func (m *Module) SendDueSchedules(ctx context.Context) (int, error) { return m.schedules.RunDue(ctx) }

// RegisterJobs registers the scheduled reports: every minute, on one replica,
// the ones that are due are made and queued for their recipients.
func (m *Module) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	register(pluginkit.BackgroundJobSpec{
		Name: "report-schedules",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "report-schedules", jobs.AdvisoryLockKeyReportSchedules, time.Minute,
				"job.report_schedules.loop_started", "job.report_schedules.loop_stopped",
				func(lockCtx context.Context) {
					if _, err := m.SendDueSchedules(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.report_schedules.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
}

func (m *Module) RegisterRoutes(r any) {}

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapReportsGeneration, NewReportsGenerationPort(m.svc)),
	)
}
