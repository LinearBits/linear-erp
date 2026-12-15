package tax

import (
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxsvc "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	taxtypes "github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		repo := taxrepo.NewPostgresRepository(deps.DB, deps.Redis)
		svc := taxsvc.NewService(deps, repo)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		return NewModule(deps, svc)
	})
}

type Module struct {
	pluginkit.NoOpMethods
	svc  taxtypes.Service
	deps pluginkit.ServiceDeps
}

func NewModule(deps pluginkit.ServiceDeps, svc taxtypes.Service) *Module {
	return &Module{svc: svc, deps: deps}
}

func (m *Module) Name() string { return "tax" }

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	taxPort := NewTaxCalculationPort(m.svc, m.deps.CRUD)
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapTaxCalculation, taxPort),
		pluginkit.BindCapability(plugincaps.CapTaxProvisioning, m),
	)
}

// RegisterRoutes mounts nothing: zones and rules are served by the generic
// entity API, and tax is computed for other modules through the capability.
func (m *Module) RegisterRoutes(any) {}
