package system

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	systemhttp "github.com/LinearBits/linear-erp/internal/modules/system/handlers/http"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

type SystemModule struct {
	pluginkit.NoOpMethods
	deps    pluginkit.ServiceDeps
	svc     types.Service
	sysRepo systemrepo.SystemRepository
	erpSec  *erpsecurity.Store
}

func NewModule(deps pluginkit.ServiceDeps, svc types.Service, sysRepo systemrepo.SystemRepository) *SystemModule {
	return &SystemModule{
		deps:    deps,
		svc:     svc,
		sysRepo: sysRepo,
		erpSec:  deps.TenantSecurity,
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
	service.RegisterModuleSettingsFunctions(reg, pluginkit.AuthorizationFromRegistry(m.deps.Registry), m.deps.TxMgr)
	service.RegisterCustomFieldFunctions(reg, m.deps.DB, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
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
