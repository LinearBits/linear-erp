package catalog

import (
	"github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type CatalogModule struct {
	svc  service.Service
	repo plugincaps.CRUDPort
	auth plugincaps.AuthorizationPort
	// productReads serves catalog.product_reads (nil without a database).
	productReads plugincaps.CatalogProductReadsPort
	// stockFacts serves catalog.stock_facts to inventory.
	stockFacts *stockfacts.Port
	pluginkit.NoOpMethods
}

func NewModule(svc service.Service, repo plugincaps.CRUDPort, auth plugincaps.AuthorizationPort) *CatalogModule {
	return &CatalogModule{
		svc:  svc,
		repo: repo,
		auth: auth,
	}
}

func init() {
	pluginkit.RegisterModule(catalogManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		ms := pluginkit.MustModuleServices(container, "catalog")
		svc := service.NewService(deps)
		pluginkit.BindModuleService(ms, pluginkit.ModuleServiceCatalog, svc)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		if deps.EntityCRUD != nil {
			deps.EntityCRUD.Register("Package", service.NewPackageService(deps))
		}
		repo := deps.CRUD
		auth := pluginkit.AuthorizationFromRegistry(deps.Registry)
		mod := NewModule(svc, repo, auth)
		mod.productReads = NewProductReadsPort(deps.DB)
		mod.stockFacts = stockfacts.New(deps.DB)
		return mod
	})
}

func (m *CatalogModule) Name() string { return "catalog" }

func (m *CatalogModule) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, "catalog"), m.svc)
}

// RegisterRoutes mounts nothing: catalog is reached through the entity API
// and its functions.
func (m *CatalogModule) RegisterRoutes(any) {}

func (m *CatalogModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapCatalogLookup, NewCatalogLookupPort(m.svc, m.repo)),
		pluginkit.BindCapability(plugincaps.CapCatalogProductSnapshot, NewCatalogProductSnapshotPort(m.repo)),
		pluginkit.BindCapability(plugincaps.CapCatalogProductReads, m.productReadsPort()),
		pluginkit.BindCapability(plugincaps.CapCatalogStockFacts, m.stockFactsPort()),
	)
}

func (m *CatalogModule) stockFactsPort() *stockfacts.Port {
	if m.stockFacts == nil {
		return stockfacts.New(nil)
	}
	return m.stockFacts
}

func (m *CatalogModule) productReadsPort() plugincaps.CatalogProductReadsPort {
	if m.productReads == nil {
		return NewProductReadsPort(nil)
	}
	return m.productReads
}
