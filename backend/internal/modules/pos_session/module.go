package possession

import (
	possessionhttp "github.com/LinearBits/linear-erp/internal/modules/pos_session/handlers/http"
	possessionsvc "github.com/LinearBits/linear-erp/internal/modules/pos_session/service"
	possessiontypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Module implements pluginkit.Module and registers POS session routes both on
// the authenticated and public routers.
type Module struct {
	deps pluginkit.ServiceDeps
	pluginkit.NoOpMethods
	svc possessiontypes.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	svc := possessionsvc.NewService(deps)
	return &Module{
		svc:  svc,
		deps: deps,
	}
}

// Service returns the underlying service for callers (tests, sibling modules).
func (m *Module) ServiceImpl() possessiontypes.Service { return m.svc }

func init() {
	pluginkit.RegisterModule(posSessionManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *Module) Name() string { return "pos_session" }

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	if locks, ok := m.svc.(plugincaps.POSPinLocksPort); ok {
		pluginkit.RegisterCapabilityBindings(registry, pluginkit.BindCapability(plugincaps.CapPOSPinLocks, locks))
	}
}

func (m *Module) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "pos_session")
	possessionhttp.NewRoutes(m.svc, pluginkit.AuthorizationFromRegistry(m.deps.Registry)).MountAuthenticated(router)
}

func (m *Module) RegisterPublicRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "pos_session")
	possessionhttp.NewRoutes(m.svc, pluginkit.AuthorizationFromRegistry(m.deps.Registry)).MountPublic(router)
}
