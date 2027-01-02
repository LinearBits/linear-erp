package finance

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository" //nolint:depguard // BE-074: module facade — same-module repository/types
	"github.com/LinearBits/linear-erp/internal/modules/finance/service"            //nolint:depguard // BE-074: module facade — same-module service
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// FinanceModule implements pluginkit.Module for the finance domain.
type FinanceModule struct {
	svc             service.Service
	repo            plugincaps.CRUDPort
	financeRepo     finrepo.FinanceRepository
	authz           plugincaps.AuthorizationPort
	companyAccess   CompanyAccessChecker
	db              db.Pool
	txMgr           db.TxManager
	outbox          events.OutboxWriter
	egress          pluginkit.EgressPort
	isPluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	ledgerOnce      sync.Once
	ledger          *journalRequests
	onlinePay       *onlinepay.Service
	pluginkit.NoOpMethods
}

func NewModule(svc service.Service, repo plugincaps.CRUDPort, financeRepo finrepo.FinanceRepository, authz plugincaps.AuthorizationPort, companyAccess CompanyAccessChecker) *FinanceModule {
	return &FinanceModule{
		svc:           svc,
		repo:          repo,
		financeRepo:   financeRepo,
		authz:         authz,
		companyAccess: companyAccess,
	}
}

func init() {
	pluginkit.RegisterModule(financeManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "finance")
		financeRepo := finrepo.NewRepository(deps.DB)
		svc := service.NewService(deps, financeRepo)
		pluginkit.BindModuleService(ms, pluginkit.ModuleServiceFinance, svc)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		repo := deps.CRUD
		mod := NewModule(svc, repo, financeRepo, pluginkit.AuthorizationFromRegistry(deps.Registry), deps.CompanyAccess)
		mod.db = deps.DB
		mod.txMgr = deps.TxMgr
		mod.outbox = deps.Outbox
		mod.egress = deps.EgressPort
		mod.isPluginEnabled = deps.IsPluginEnabled
		mod.onlinePay = deps.OnlinePay
		service.HandleOnlineInvoicePayments(deps.OnlinePay, svc)
		return mod
	})
}

func (m *FinanceModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.db)
	enabledFn := m.isPluginEnabled
	if enabledFn == nil {
		enabledFn = func(context.Context, string, string) bool { return false }
	}
	rates := service.NewExchangeRateJob(pool, m.txMgr, m.egress, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "exchange-rates",
		Run: func(ctx context.Context) {
			jobs.RunDailyAt(ctx, pool, "exchange-rates", jobs.AdvisoryLockKeyExchangeRates, 15*time.Minute, rates.RunDaily)
		},
	})
	journalSchedules := service.NewJournalScheduleJob(pool, m.svc, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "recurring-journals",
		Run: func(ctx context.Context) {
			// 01:00 UTC daily on one replica: writes the due copies of repeating
			// journals, posts the ones to be posted, and reverses the journals
			// whose day has come on their company's calendar.
			jobs.RunDailyAt(ctx, pool, "recurring-journals", jobs.AdvisoryLockKeyRecurringJournals, time.Hour, journalSchedules.RunDaily)
		},
	})
	revenue := service.NewRevenueRecognitionJob(pool, m.svc, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "revenue-recognition",
		Run: func(ctx context.Context) {
			// 00:45 UTC daily on one replica, after the subscription renewals:
			// recognises the deferred revenue months due by each company's local today.
			jobs.RunDailyAt(ctx, pool, "revenue-recognition", jobs.AdvisoryLockKeyRevenueRecognition, 45*time.Minute, revenue.RunDaily)
		},
	})
	reminders := service.NewCollectionRemindersJob(pool, m.svc, enabledFn)
	register(pluginkit.BackgroundJobSpec{
		Name: "collection-reminders",
		Run: func(ctx context.Context) {
			// Hourly on one replica: emails late payers for the companies that
			// asked for it, each in its own working day.
			jobs.RunPeriodicLocked(ctx, pool, "collection-reminders", jobs.AdvisoryLockKeyCollectionReminders, time.Hour,
				"job.collection_reminders.loop_started", "job.collection_reminders.loop_stopped", reminders.Run)
		},
	})
	ledger := m.journalRequests()
	register(pluginkit.BackgroundJobSpec{
		Name: "journal-request-retry",
		Run: func(ctx context.Context) {
			// Posts the journals other suites asked for that the ledger refused
			// (or that waited for finance to be turned on), on one replica.
			jobs.RunPeriodicLocked(ctx, pool, "journal-request-retry", jobs.AdvisoryLockKeyJournalRequestRetry, 5*time.Minute,
				"job.journal_request_retry.loop_started", "job.journal_request_retry.loop_stopped",
				func(lockCtx context.Context) {
					if n, err := ledger.retryAllPending(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.journal_request_retry.failed",
							logging.ErrorAttr(err), slog.Int("posted", n))
					}
				})
		},
	})
}

// journalRequests is the module's one journal request ledger.
func (m *FinanceModule) journalRequests() *journalRequests {
	m.ledgerOnce.Do(func() {
		enabled := func(ctx context.Context, tenantID, companyID string) bool {
			return pluginkit.CompanyHasApps(ctx, m.isPluginEnabled, tenantID, companyID, "finance")
		}
		m.ledger = NewJournalRequestsPort(NewFinancePostPort(m.svc, m.repo), m.repo, m.db, m.txMgr, enabled).(*journalRequests)
		// Reports a deferred journal posted to the suite that asked for it.
		m.ledger.outbox = m.outbox
	})
	return m.ledger
}

func (m *FinanceModule) Name() string { return "finance" }

func (m *FinanceModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "finance")
	service.RegisterFunctions(reg, m.svc)
	service.RegisterOnlinePaymentFunctions(reg, m.onlinePay, m.svc)
	service.RegisterOnlineRefundFunctions(reg, m.onlinePay, m.svc)
}

// RegisterRoutes mounts nothing: finance is served by its functions and the
// generic entity API.
func (m *FinanceModule) RegisterRoutes(any) {}

func (m *FinanceModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	fxPort := NewCurrencyExchangePort(m.svc)
	financeLookup := NewFinanceLookupPort(m.svc, m.financeRepo, m.repo, m.companyAccess)
	postPort := NewFinancePostPort(m.svc, m.repo)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapCurrencyExchange, fxPort),
		pluginkit.BindCapability(plugincaps.CapFinanceLookup, financeLookup),
		pluginkit.BindCapability(plugincaps.CapFinancePost, postPort),
		pluginkit.BindCapability(plugincaps.CapFinanceProvisioning, m),
		pluginkit.BindCapability(plugincaps.CapJournalRequests, m.journalRequests()),
		pluginkit.BindCapability(plugincaps.CapFinanceReceivables, NewFinanceReceivablesPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapDepositHolding, NewDepositHoldingPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapOrderDeposits, m.svc),
		pluginkit.BindCapability(plugincaps.CapFinanceDocuments, finrepo.NewDocumentsPort(m.db)),
		pluginkit.BindCapability(plugincaps.CapInvoiceUnits, m.svc),
		pluginkit.BindCapability(plugincaps.CapEInvoices, m.svc),
	)
}
