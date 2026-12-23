package hr

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type HRModule struct {
	svc service.Service
	// identity serves the employees linked to user accounts (hr.accounts,
	// hr.till_staff).
	identity *identity.Port
	crud     plugincaps.CRUDPort
	deps     pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

func NewModule(svc service.Service) *HRModule {
	return &HRModule{svc: svc}
}

func init() {
	pluginkit.RegisterModule(hrManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "hr")
		svc := service.NewService(deps)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		if deps.EntityCRUD != nil {
			deps.EntityCRUD.Register("LeaveType", service.NewLeaveTypeService(deps))
		}
		mod := NewModule(svc)
		mod.identity = identity.New(deps.DB)
		mod.crud = deps.CRUD
		mod.deps = deps
		return mod
	})
}

func (m *HRModule) Name() string { return "hr" }

// RegisterJobs registers the employment day job: hourly on one replica, so a
// change takes effect and a leaver's access closes within an hour of midnight
// wherever the company is. Sign-in at a till stops at midnight by itself.
func (m *HRModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	var enabled func(ctx context.Context, tenantID, pluginID string) bool
	if m.deps.PluginEnabled != nil {
		enabled = m.deps.IsPluginEnabled
	}
	day := service.NewEmploymentDayJob(pool, m.svc, enabled)
	register(pluginkit.BackgroundJobSpec{
		Name: "employment-day",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "employment-day", jobs.AdvisoryLockKeyEmploymentDay, time.Hour,
				"job.employment_day.loop_started", "job.employment_day.loop_stopped",
				func(lockCtx context.Context) {
					if err := day.Run(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.employment_day.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
}

func (m *HRModule) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "hr"), m.svc)
}

func (m *HRModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	lookupPort := NewHRLookupPort(m.svc)
	bindings := []pluginkit.CapabilityBinding{pluginkit.BindCapability(plugincaps.CapHRLookup, lookupPort)}
	if calendar, ok := m.svc.(plugincaps.HRCalendarPort); ok {
		bindings = append(bindings, pluginkit.BindCapability(plugincaps.CapHRCalendar, calendar))
	}
	if clock, ok := m.svc.(plugincaps.HRTillClockPort); ok {
		bindings = append(bindings, pluginkit.BindCapability(plugincaps.CapHRTillClock, clock))
	}
	if attendance, ok := m.svc.(plugincaps.HRAttendancePort); ok {
		bindings = append(bindings, pluginkit.BindCapability(plugincaps.CapHRAttendance, attendance))
	}
	if leaving, ok := m.svc.(plugincaps.HRLeavingPort); ok {
		bindings = append(bindings, pluginkit.BindCapability(plugincaps.CapHRLeaving, leaving))
	}
	if m.identity != nil {
		bindings = append(bindings,
			pluginkit.BindCapability(plugincaps.CapHRAccounts, m.identity),
			pluginkit.BindCapability(plugincaps.CapHRTillStaff, m.identity),
		)
	}
	pluginkit.RegisterCapabilityBindings(registry, bindings...)
}

// RegisterRoutes mounts nothing: HR is served by its functions and the
// generic entity API.
func (m *HRModule) RegisterRoutes(any) {}
