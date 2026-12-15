package export

import (
	"github.com/go-chi/chi/v5"

	exporthttp "github.com/LinearBits/linear-erp/internal/modules/export/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/export/service"
	"github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Module implements the pluginkit.Module interface for data export.
type Module struct {
	svc   types.ExportService
	authz plugincaps.AuthorizationPort
	pluginkit.NoOpMethods
}

// NewModule creates the export module.
func NewModule(svc types.ExportService, authz plugincaps.AuthorizationPort) *Module {
	return &Module{
		svc:   svc,
		authz: authz,
	}
}

func init() {
	pluginkit.RegisterModule(exportManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "export")
		svc := service.NewService(deps, deps.Config.ExportMaxRows)
		if deps.EntityCRUD != nil {
			deps.EntityCRUD.Register("ImportHistory", service.NewImportHistoryService(deps))
		}
		return NewModule(svc, pluginkit.AuthorizationFromRegistry(deps.Registry))
	})
}

func (m *Module) Name() string { return "export" }

func (m *Module) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "export")
	r.Route("/export", func(r chi.Router) {
		exporthttp.NewRoutes(m.svc, m.authz).Mount(r)
	})
}
