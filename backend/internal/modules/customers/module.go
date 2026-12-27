package customers

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	"github.com/LinearBits/linear-erp/internal/modules/customers/customerpage"
	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// CustomersModule implements pluginkit.Module for the customers domain: the
// customer entities, their functions, and the lookup and store-credit
// capabilities.
type CustomersModule struct {
	deps     pluginkit.ServiceDeps
	svc      service.Service
	contacts *service.Contacts
	merger   *service.Merger
	asked    *service.Enquiries
	segments *service.Segments
	mailings *service.Campaigns
	page     *customerpage.Service
	pluginkit.NoOpMethods
}

func NewModule(deps pluginkit.ServiceDeps, svc service.Service) *CustomersModule {
	segments := service.NewSegments(deps, repository.NewRepository(deps.DB))
	return &CustomersModule{
		deps:     deps,
		svc:      svc,
		contacts: service.NewContacts(deps, repository.NewRepository(deps.DB)),
		merger:   service.NewMerger(deps, repository.NewRepository(deps.DB), svc),
		asked:    service.NewEnquiries(deps, repository.NewRepository(deps.DB)),
		segments: segments,
		mailings: service.NewCampaigns(deps, repository.NewRepository(deps.DB), segments, svc),
		page:     customerpage.New(deps),
	}
}

func init() {
	pluginkit.RegisterModule(customersManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "customers")
		svc := service.NewService(deps)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(deps, svc)
	})
}

func (m *CustomersModule) Name() string { return "customers" }

// Segments is the service that works out who is in each customer segment.
func (m *CustomersModule) Segments() *service.Segments { return m.segments }

// Campaigns is the service that mails the customers of a segment.
func (m *CustomersModule) Campaigns() *service.Campaigns { return m.mailings }

// RegisterPublicRoutes mounts the page a customer opens without an account, lets
// the reader of a campaign mail stop the next one, and serves the image and the
// links of a campaign mail that counts its reading.
func (m *CustomersModule) RegisterPublicRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "customers")
	m.page.Mount(r)
	m.mailings.MountStopEmails(r)
	m.mailings.MountReading(r)
}

func (m *CustomersModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "customers")
	service.RegisterFunctions(reg, m.svc)
	service.RegisterInsightFunctions(reg, service.NewInsights(m.deps))
	service.RegisterConsentFunctions(reg, m.svc, repository.NewRepository(m.deps.DB), m.deps.TxMgr)
	service.RegisterContactFunctions(reg, m.contacts)
	service.RegisterMergeFunctions(reg, m.merger)
	service.RegisterEnquiryFunctions(reg, m.asked)
	service.RegisterSegmentFunctions(reg, m.segments)
	service.RegisterCampaignFunctions(reg, m.mailings)
	m.page.RegisterFunctions(reg)
}

// RegisterJobs collects what still came in for a card after it was joined to
// another, and works out the segments that are due: hourly, on one replica.
// Campaigns that are going out write their next mails every minute.
func (m *CustomersModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	register(pluginkit.BackgroundJobSpec{
		Name: "joined-customers",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "joined-customers", jobs.AdvisoryLockKeyJoinedCustomers, time.Hour,
				"job.joined_customers.loop_started", "job.joined_customers.loop_stopped",
				func(ctx context.Context) {
					if err := m.merger.CollectLate(ctx); err != nil {
						logging.InfraEvent(ctx, slog.LevelWarn, "job.joined_customers.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
	register(pluginkit.BackgroundJobSpec{
		Name: "customer-segments",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "customer-segments", jobs.AdvisoryLockKeySegments, time.Hour,
				"job.customer_segments.loop_started", "job.customer_segments.loop_stopped",
				func(ctx context.Context) {
					if err := m.segments.RefreshDue(ctx); err != nil {
						logging.InfraEvent(ctx, slog.LevelWarn, "job.customer_segments.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
	register(pluginkit.BackgroundJobSpec{
		Name: "customer-campaigns",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "customer-campaigns", jobs.AdvisoryLockKeyCampaigns, time.Minute,
				"job.customer_campaigns.loop_started", "job.customer_campaigns.loop_stopped",
				func(ctx context.Context) {
					if err := m.mailings.SendDue(ctx); err != nil {
						logging.InfraEvent(ctx, slog.LevelWarn, "job.customer_campaigns.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
}

// RegisterRoutes mounts nothing: customers is reached through its functions.
func (m *CustomersModule) RegisterRoutes(any) {}

func (m *CustomersModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapCustomerLookup, NewCustomerLookupPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapCustomerCredit, plugincaps.CustomerCreditPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapCustomerSignup, accountsport.New(m.deps.DB)),
		pluginkit.BindCapability(plugincaps.CapCustomerLoyaltyMirror, accountsport.New(m.deps.DB)),
		pluginkit.BindCapability(plugincaps.CapCollectionContacts, plugincaps.CollectionContactsPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapInvoiceContacts, plugincaps.InvoiceContactsPort(m.contacts)),
		pluginkit.BindCapability(plugincaps.CapCustomerSegments, plugincaps.CustomerSegmentsPort(m.segments)),
	)
	membershiprule.RegisterSpending(m.segments.Spent)
}
