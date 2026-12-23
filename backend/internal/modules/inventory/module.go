package inventory

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	invrepo "github.com/LinearBits/linear-erp/internal/modules/inventory/repository"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/warehouseprov"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// InventoryModule implements pluginkit.Module for the inventory domain. It has
// no REST routes: clients use its functions and the entity API.
type InventoryModule struct {
	svc             service.Service
	db              db.Pool
	isPluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	// pluginEnabled gates the deferred invoice stock subscriber; txMgr runs it.
	pluginEnabled events.PluginEnabledFn
	txMgr         db.TxManager
	// capabilities resolves catalog.stock_facts for the tracking port.
	capabilities pluginkit.ServiceRegistry
	pluginkit.NoOpMethods
}

func NewModule(svc service.Service, pool db.Pool) *InventoryModule {
	return &InventoryModule{svc: svc, db: pool}
}

func init() {
	pluginkit.RegisterModule(inventoryManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "inventory")
		svc := service.NewService(deps)
		pluginkit.BindModuleService(ms, pluginkit.ModuleServiceInventory, svc)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		mod := NewModule(svc, deps.DB)
		mod.isPluginEnabled = deps.IsPluginEnabled
		mod.pluginEnabled = deps.PluginEnabled
		mod.txMgr = deps.TxMgr
		mod.capabilities = deps.Registry
		return mod
	})
}

func (m *InventoryModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.db)
	enabledFn := m.isPluginEnabled
	if enabledFn == nil {
		enabledFn = func(context.Context, string, string) bool { return false }
	}
	reservationExpiry := invrepo.NewReservationExpiryJob(pool, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "stock-reservation-expiry",
		Run: func(ctx context.Context) {
			// Releases expired stock holds on one replica per tick.
			jobs.RunPeriodicLocked(ctx, pool, "stock-reservation-expiry", jobs.AdvisoryLockKeyStockReservationExpiry, 5*time.Minute,
				"job.stock_reservation_expiry.loop_started", "job.stock_reservation_expiry.loop_stopped",
				func(lockCtx context.Context) {
					if n, err := reservationExpiry.RunOnce(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.stock_reservation_expiry.failed",
							logging.ErrorAttr(err), slog.Int("released", n))
					}
				})
		},
	})
	stockValue := invrepo.NewStockValueJob(pool, m.svc, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "stock-value-days",
		Run: func(ctx context.Context) {
			// Every quarter of an hour, so each company's day is recorded soon
			// after it ends in the company's own time zone.
			jobs.RunPeriodicLocked(ctx, pool, "stock-value-days", jobs.AdvisoryLockKeyStockValueDays, 15*time.Minute,
				"job.stock_value_days.loop_started", "job.stock_value_days.loop_stopped",
				func(lockCtx context.Context) {
					if n, err := stockValue.RunOnce(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.stock_value_days.failed",
							logging.ErrorAttr(err), slog.Int("recorded", n))
					}
				})
		},
	})
}

func (m *InventoryModule) Name() string { return "inventory" }

func (m *InventoryModule) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "inventory"), m.svc)
}

func (m *InventoryModule) RegisterRoutes(any) {}

func (m *InventoryModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	stockPort := NewStockPort(m.svc)
	lookupPort := NewInventoryLookupPort(m.svc)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapInventoryStock, stockPort),
		pluginkit.BindCapability(plugincaps.CapInventoryLookup, lookupPort),
		pluginkit.BindCapability(plugincaps.CapInvoiceStock, plugincaps.InvoiceStockPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapSalesOrderStock, plugincaps.SalesOrderStockPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapInventoryTracking, NewInventoryTrackingPort(m.db, m.catalogStockFacts)),
		pluginkit.BindCapability(plugincaps.CapInventoryProvisioning, warehouseprov.New(m.db)),
		pluginkit.BindCapability(plugincaps.CapInventoryLowStock, NewLowStockPort(m.db, m.catalogStockFacts)),
		pluginkit.BindCapability(plugincaps.CapInventoryReorder, NewReorderPort(m.db, m.catalogStockFacts)),
	)
}

// catalogStockFacts resolves catalog.stock_facts for one call.
func (m *InventoryModule) catalogStockFacts(ctx context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
	if m.capabilities == nil {
		return nil, false, nil
	}
	return pluginkit.ResolveOptional(ctx, m.capabilities, pluginkit.CatalogStockFactsCapability)
}
