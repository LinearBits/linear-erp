package promotions

import (
	promotionssvc "github.com/LinearBits/linear-erp/internal/modules/promotions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		svc := promotionssvc.NewCRUDService(deps)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(deps, svc, promotionssvc.New(deps))
	})
}

type Module struct {
	pluginkit.NoOpMethods
	crud   crud.Service
	domain *promotionssvc.Service
}

func NewModule(_ pluginkit.ServiceDeps, svc crud.Service, domain *promotionssvc.Service) *Module {
	return &Module{crud: svc, domain: domain}
}

func (m *Module) Name() string { return "promotions" }

func (m *Module) RegisterFunctions(registry any) {
	reg := functions.MustRegistry(registry, "promotions")
	promotionssvc.RegisterFunctions(reg, m.domain)
}

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapPromotionsLookup, NewPromotionsLookupPort(m.crud)),
	)
}

// RegisterRoutes mounts nothing: promotions are served by the generic entity
// API and the lifecycle functions.
func (m *Module) RegisterRoutes(any) {}
