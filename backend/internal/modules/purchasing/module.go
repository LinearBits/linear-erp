package purchasing

import (
	"context"
	"time"

	purchasingrepo "github.com/LinearBits/linear-erp/internal/modules/purchasing/repository"
	purchasingsvc "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(purchasingManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "purchasing")
		orders := purchasingsvc.NewService(deps)
		rfqs, quotations := purchasingsvc.NewRFQServices(deps)
		RegisterCRUDServices(deps.EntityCRUD, orders, rfqs, quotations, purchasingsvc.NewPurchaseRequestService(deps))
		return NewModule(deps, purchasingsvc.NewDomain(deps, purchasingrepo.NewRepository(deps.DB), orders, rfqs))
	})
}

type PurchasingModule struct {
	pluginkit.NoOpMethods
	deps   pluginkit.ServiceDeps
	domain *purchasingsvc.DomainService
}

func NewModule(deps pluginkit.ServiceDeps, domain *purchasingsvc.DomainService) *PurchasingModule {
	return &PurchasingModule{deps: deps, domain: domain}
}

func (m *PurchasingModule) Name() string { return "purchasing" }

func (m *PurchasingModule) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	reorder := purchasingsvc.NewReorderJob(m.domain, m.deps.IsPluginEnabled)
	register(pluginkit.BackgroundJobSpec{
		Name: "reorder-drafts",
		Run: func(ctx context.Context) {
			// 03:30 UTC daily on one replica, before the shops' buyers start.
			jobs.RunDailyAt(ctx, jdeps.EffectivePool(m.deps.DB), "reorder-drafts", jobs.AdvisoryLockKeyReorderDrafts, 3*time.Hour+30*time.Minute, reorder.RunDaily)
		},
	})
}

func (m *PurchasingModule) RegisterFunctions(registry any) {
	purchasingsvc.RegisterFunctions(functions.MustRegistry(registry, "purchasing"), m.domain)
}

// RegisterRoutes mounts nothing: purchase orders use the generic entity API
// and the functions above.
func (m *PurchasingModule) RegisterRoutes(any) {}

func (m *PurchasingModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapPurchasingLookup, NewPurchasingLookupPort(m.deps.CRUD)),
		pluginkit.BindCapability(plugincaps.CapPurchasingReceive, NewPurchasingReceivePort()),
		pluginkit.BindCapability(plugincaps.CapPurchasingCommitments, NewCommitmentsPort(m.deps.DB)),
	)
}
