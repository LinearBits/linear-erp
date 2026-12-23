package customers

import (
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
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
	pluginkit.NoOpMethods
}

func NewModule(deps pluginkit.ServiceDeps, svc service.Service) *CustomersModule {
	return &CustomersModule{
		deps:     deps,
		svc:      svc,
		contacts: service.NewContacts(deps, repository.NewRepository(deps.DB)),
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

func (m *CustomersModule) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "customers")
	service.RegisterFunctions(reg, m.svc)
	service.RegisterInsightFunctions(reg, service.NewInsights(m.deps))
	service.RegisterConsentFunctions(reg, m.svc, repository.NewRepository(m.deps.DB), m.deps.TxMgr)
	service.RegisterContactFunctions(reg, m.contacts)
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
	)
}
