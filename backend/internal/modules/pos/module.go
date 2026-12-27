package pos

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	"github.com/LinearBits/linear-erp/internal/modules/pos/registerprov"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type POSModule struct {
	svc    service.Service
	deps   pluginkit.ServiceDeps
	online *online.Service
	pluginkit.NoOpMethods
}

func NewModule(svc service.Service, deps pluginkit.ServiceDeps) *POSModule {
	m := &POSModule{svc: svc, deps: deps}
	if till, ok := svc.(online.Till); ok {
		m.online = online.New(deps, till)
		m.online.RegisterMessages()
		m.online.HandlePayments()
	}
	return m
}

func init() {
	pluginkit.RegisterModule(posManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "pos")
		svc := service.NewService(deps, newPOSRepository(deps.DB, deps.Registry))
		pluginkit.BindModuleService(ms, pluginkit.ModuleServicePOS, svc)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(svc, deps)
	})
}

func (m *POSModule) Name() string { return "pos" }

func (m *POSModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	posReconciliation := service.NewReconciliationJob(
		repository.NewPostgresEntityRepository(pool),
		newPOSRepository(pool, m.deps.Registry),
		pluginkit.SystemLookupFromRegistry(m.deps.Registry),
		m.deps.IsPluginEnabled,
	).TellBy(pluginkit.AuthorizationFromRegistry(m.deps.Registry), m.deps.TxMgr)
	register(pluginkit.BackgroundJobSpec{
		Name: "pos-reconciliation",
		Run: func(ctx context.Context) {
			// 02:00 UTC daily on one replica; RunDaily reconciles the prior UTC day.
			jobs.RunDailyAt(ctx, pool, "pos-reconciliation", jobs.AdvisoryLockKeyPOSReconciliation, 2*time.Hour, posReconciliation.RunDaily)
		},
	})
	if m.online == nil {
		return
	}
	register(pluginkit.BackgroundJobSpec{
		Name: "online-order-payments",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "online-order-payments", jobs.AdvisoryLockKeyOnlineOrderPayments, time.Minute,
				"job.online_order_payments.loop_started", "job.online_order_payments.loop_stopped",
				func(ctx context.Context) {
					if err := m.online.Sweep(ctx, pool); err != nil {
						logging.InfraEvent(ctx, slog.LevelWarn, "job.online_order_payments.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
}

// RegisterNullCompanyCleanups contributes POS cashier session NULL-company
// reporting to the platform session-cleanup job.
func (m *POSModule) RegisterNullCompanyCleanups(register func(pluginkit.NullCompanyCleanupHook)) {
	register(ReportNullCompanyLongRunningCashierSessions)
}

func (m *POSModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "pos")
	service.RegisterFunctions(reg, m.svc, m.deps)
	service.RegisterShopPrinterFunctions(reg)
	service.RegisterPosFeatureSwitchFunctions(reg, features.NewService(repository.NewPostgresEntityRepository(m.deps.DB)))
	if m.online != nil {
		online.RegisterFunctions(reg, m.online)
	}
}

func (m *POSModule) RegisterRoutes(any) {}

// RegisterPublicRoutes mounts the page a restaurant's guests order from.
func (m *POSModule) RegisterPublicRoutes(router any) {
	if m.online != nil {
		pluginkit.WithChiRouter(m.online.Mount)(router)
	}
}

// RegisterRetentionHooks empties the contact details on old online orders.
func (m *POSModule) RegisterRetentionHooks(deps pluginkit.RetentionDeps, register func(pluginkit.RetentionHook)) {
	register(pluginkit.RetentionHook{
		Name: "online-order-guests",
		Run: func(ctx context.Context, pool db.Pool) error {
			return online.ForgetGuests(ctx, deps.EffectivePool(pool))
		},
	})
}

func (m *POSModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	sessionOps := NewSessionOpsPort(m.svc)
	lookupPort := NewPOSLookupPort(m.svc)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapPOSSessionOps, sessionOps),
		pluginkit.BindCapability(plugincaps.CapPOSLookup, lookupPort),
		pluginkit.BindCapability(plugincaps.CapPOSRegisters, NewRegistersPort(m.deps.DB)),
		pluginkit.BindCapability(plugincaps.CapPOSProvisioning, registerprov.New(m.deps.DB)),
	)
	if m.online != nil {
		pluginkit.RegisterCapabilityBindings(registry, pluginkit.BindCapability(plugincaps.CapOnlineOrders, m.online))
	}
}

// newPOSRepository is the POS repository reading the sale payments finance
// recorded (finance.documents) for the drawer and tender totals.
func newPOSRepository(pool db.Pool, registry pluginkit.ServiceRegistry) *posrepo.PostgresRepository {
	repo := posrepo.NewRepository(pool)
	if registry == nil {
		return repo
	}
	return repo.WithSalePayments(pluginkit.NewPort(registry, pluginkit.FinanceDocumentsCapability).Resolve)
}
