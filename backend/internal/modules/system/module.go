package system

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	systemhttp "github.com/LinearBits/linear-erp/internal/modules/system/handlers/http"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

type SystemModule struct {
	pluginkit.NoOpMethods
	deps    pluginkit.ServiceDeps
	svc     types.Service
	sysRepo systemrepo.SystemRepository
	erpSec  *erpsecurity.Store
	// workspaces copies and erases whole workspaces in the background.
	workspaces *workspacedata.Service
	// privacy answers the requests of customers and employees about their data.
	privacy *personaldata.Service
}

func NewModule(deps pluginkit.ServiceDeps, svc types.Service, sysRepo systemrepo.SystemRepository) *SystemModule {
	return &SystemModule{
		deps:    deps,
		svc:     svc,
		sysRepo: sysRepo,
		erpSec:  deps.TenantSecurity,

		workspaces: workspacedata.New(deps.Config, deps.DB, deps.TxMgr),
		privacy:    personaldata.New(deps.Config, deps.DB, deps.TxMgr, deps.CRUD),
	}
}

func init() {
	pluginkit.RegisterModule(systemManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "system")
		// Auth's account provisioning comes through the auth.service
		// capability (no import of the auth module), resolved on every call.
		authSvc := pluginkit.AuthServiceFromRegistry(deps.Registry)
		sysRepo := systemrepo.NewRepository(deps.DB)
		svc := service.BootstrapService(deps, sysRepo, authSvc)
		pluginkit.BindModuleService(ms, pluginkit.ModuleServiceSystem, svc)
		service.RegisterGlobalCRUDEntities(deps, svc)
		// Approval routing and self-approval read the company's workflow settings.
		workflowsettings.SetReader(deps.CRUD)
		return NewModule(deps, svc, sysRepo)
	})
}

func (m *SystemModule) Name() string { return "system" }

// Shutdown implements pluginkit.Shutdowner: it waits for notification and
// welcome emails still being sent.
func (m *SystemModule) Shutdown(ctx context.Context) error {
	return service.DrainBackgroundEmails(ctx)
}

func (m *SystemModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "system")
	service.RegisterFunctions(reg, m.svc)
	service.RegisterSignInRuleFunctions(reg, m.erpSec)
	service.RegisterWorkspaceDataFunctions(reg, m.workspaces)
	service.RegisterPrivacyFunctions(reg, m.privacy, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
	service.RegisterModuleSettingsFunctions(reg, pluginkit.AuthorizationFromRegistry(m.deps.Registry), m.deps.TxMgr)
	service.RegisterCustomFieldFunctions(reg, m.deps.DB, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
	service.RegisterApprovalStandInFunctions(reg, m.deps, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
	service.RegisterCompanyMailFunctions(reg, m.deps)
	service.RegisterOnlinePaymentFunctions(reg, m.deps)
	service.RegisterCompanyTextFunctions(reg, m.deps)
	service.RegisterPendingApprovals(reg, pluginkit.AuthorizationFromRegistry(m.deps.Registry), m.deps.TxMgr, m.deps.CRUD)
}

func (m *SystemModule) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "system")
	authz := pluginkit.AuthorizationFromRegistry(m.deps.Registry)
	r.Mount("/system", systemhttp.NewRoutes(authz).Routes())
	systemhttp.NewTenantSecurityRoutes(m.erpSec, authz).Mount(r)
}

func (m *SystemModule) RegisterPublicRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "system")
	systemhttp.NewRoutes(pluginkit.AuthorizationFromRegistry(m.deps.Registry)).MountPublic(r)
	systemhttp.MountWorkspaceExportDownload(r, m.workspaces)
	systemhttp.MountPrivacyCopyDownload(r, m.privacy)
	systemhttp.MountPaymentWebhooks(r, m.deps)
	service.MountTextReplies(r, m.deps)
}

// RegisterJobs makes the copies owners ask for, finishes the erasure of people
// and, on a server that was told to, erases the workspaces whose time to be
// restored is over.
func (m *SystemModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	background := workspacedata.New(m.deps.Config, pool, m.deps.TxMgr)
	register(pluginkit.BackgroundJobSpec{
		Name: "workspace-copies",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "workspace-copies", jobs.AdvisoryLockKeyWorkspaceCopies, 20*time.Second,
				"job.workspace_copies.loop_started", "job.workspace_copies.loop_stopped",
				func(lockCtx context.Context) {
					if err := background.RunExports(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelError, "job.workspace_copies.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
	people := personaldata.New(m.deps.Config, pool, m.deps.TxMgr, m.deps.CRUD)
	register(pluginkit.BackgroundJobSpec{
		Name: "privacy-erasures",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "privacy-erasures", jobs.AdvisoryLockKeyPrivacyErasures, 15*time.Minute,
				"job.privacy_erasures.loop_started", "job.privacy_erasures.loop_stopped", people.RunDue)
		},
	})
	if !background.ErasureEnabled() {
		return
	}
	register(pluginkit.BackgroundJobSpec{
		Name: "workspace-erasure",
		Run: func(ctx context.Context) {
			// 03:40 UTC daily on one replica, after the nightly backup.
			jobs.RunDailyAt(ctx, pool, "workspace-erasure", jobs.AdvisoryLockKeyWorkspaceErasure, 3*time.Hour+40*time.Minute, background.RunErasure)
		},
	})
}

// RegisterSubscribers tells approvers and requesters about approval requests,
// employees that their payslip is ready, (when the company asks for it)
// administrators that a workflow run failed, and whoever can act on it about
// late tickets, overdue invoices and tasks and low stock.
func (m *SystemModule) RegisterSubscribers(bus *events.Bus) {
	service.RegisterApprovalNotifications(bus, m.deps)
	service.RegisterPayslipNotifications(bus, m.deps)
	service.RegisterWorkflowRunNotifications(bus, m.deps)
	service.RegisterBusinessNotifications(bus, m.deps)
}

func (m *SystemModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	lookupPort := NewSystemLookupPort(m.sysRepo)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapSystemLookup, lookupPort),
	)
}
