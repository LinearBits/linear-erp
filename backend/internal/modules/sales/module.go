package sales

import (
	"context"
	"log/slog"
	"time"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// SalesModule implements pluginkit.Module for the sales domain.
type SalesModule struct {
	svc  service.Service
	deps pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

// NewModule creates a SalesModule from the sales service.
func NewModule(svc service.Service, deps pluginkit.ServiceDeps) *SalesModule {
	return &SalesModule{svc: svc, deps: deps}
}

func init() {
	pluginkit.RegisterModule(salesManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "sales")
		svc := service.NewService(deps)
		pluginkit.BindModuleService(ms, pluginkit.ModuleServiceSales, svc)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(svc, deps)
	})
}

func (m *SalesModule) Name() string { return "sales" }

func (m *SalesModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	// Sale, void and return journals the ledger refused are retried by
	// finance's journal request ledger (finance-journal-request-retry).
	if expirer, ok := any(m.svc).(service.QuotationExpirer); ok {
		quotationExpiry := service.NewQuotationExpiryJob(pool, expirer, m.deps.IsPluginEnabled)
		register(pluginkit.BackgroundJobSpec{
			Name: "quotation-expiry",
			Run: func(ctx context.Context) {
				// Expires sent quotations past their valid-until day, hourly on one replica.
				jobs.RunPeriodicLocked(ctx, pool, "quotation-expiry", jobs.AdvisoryLockKeyQuotationExpiry, time.Hour,
					"job.quotation_expiry.loop_started", "job.quotation_expiry.loop_stopped",
					func(lockCtx context.Context) {
						if _, err := quotationExpiry.RunOnce(lockCtx); err != nil {
							logging.InfraEvent(lockCtx, slog.LevelWarn, "job.quotation_expiry.failed", logging.ErrorAttr(err))
						}
					})
			},
		})
	}
	if sender, ok := any(m.svc).(service.QueuedInvoiceSender); ok && pool != nil {
		register(pluginkit.BackgroundJobSpec{
			Name: "invoice-emails",
			Run: func(ctx context.Context) {
				// Sends what subscriptions and recurring invoices queued, every minute on one replica.
				jobs.RunPeriodicLocked(ctx, pool, "invoice-emails", jobs.AdvisoryLockKeyInvoiceEmails, time.Minute,
					"job.invoice_emails.loop_started", "job.invoice_emails.loop_stopped",
					func(lockCtx context.Context) {
						if err := service.SendQueuedInvoices(lockCtx, pool, sender, m.deps.IsPluginEnabled); err != nil {
							logging.InfraEvent(lockCtx, slog.LevelWarn, "job.invoice_emails.failed", logging.ErrorAttr(err))
						}
					})
			},
		})
	}
}

func (m *SalesModule) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "sales"), m.svc)
}

// RegisterRoutes mounts nothing: sales is reached through its functions.
func (m *SalesModule) RegisterRoutes(any) {}

func (m *SalesModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	repo := m.deps.CRUD
	customerLookup := pluginkit.CustomerLookupFromRegistry(m.deps.Registry)
	policyPort := NewPolicyPort()
	pricingPort := NewPricingPort(repo, customerLookup, pluginkit.CatalogLookupFromRegistry(m.deps.Registry))
	promotionsPort := NewPromotionsPort(repo, pluginkit.PromotionsLookupFromRegistry(m.deps.Registry), customerLookup)
	salesLookupPort := NewSalesLookupPort(repo, m.deps.DB)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapSalesPolicy, policyPort),
		pluginkit.BindCapability(plugincaps.CapSalesPricing, pricingPort),
		pluginkit.BindCapability(plugincaps.CapSalesPromotions, promotionsPort),
		pluginkit.BindCapability(plugincaps.CapSalesLookup, salesLookupPort),
		pluginkit.BindCapability(plugincaps.CapSalesCheckout, NewCheckoutPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapSalesReporting, salesrepo.NewReportingPort(m.deps.DB)),
		pluginkit.BindCapability(plugincaps.CapInvoiceEmails, service.NewInvoiceEmailQueue(m.deps.DB, m.deps.TxMgr)),
	)
}
