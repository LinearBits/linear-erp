package templates

import (
	"github.com/go-chi/chi/v5"

	templateshttp "github.com/LinearBits/linear-erp/internal/modules/templates/handlers/http"
	templatesrepo "github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	templateservice "github.com/LinearBits/linear-erp/internal/modules/templates/service"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type Module struct {
	svc   types.Service
	saved types.SavedTemplateService
	authz plugincaps.AuthorizationPort
	pluginkit.NoOpMethods
}

func NewModule(svc types.Service, authz plugincaps.AuthorizationPort) *Module {
	return &Module{
		svc:   svc,
		authz: authz,
	}
}

func init() {
	pluginkit.RegisterModule(templatesManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "templates")
		repo := templatesrepo.NewRepository(deps.DB, deps.CRUD)
		partials := templateengine.NewPartialRegistry()
		svc := templateservice.NewService(deps, repo, partials)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		if deps.EntityCRUD != nil {
			deps.EntityCRUD.Register("TemplatePartial", templateservice.NewTemplatePartialService(deps))
		}
		authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
		m := NewModule(svc, authz)
		if deps.DB != nil {
			m.saved = templateservice.NewSavedTemplates(templatesrepo.NewSavedTemplateStore(deps.DB), authz).WithUsers(deps.CRUD)
		}
		return m
	})
}

func (m *Module) Name() string { return "templates" }

func (m *Module) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "templates")
	r.Route("/templates", func(r chi.Router) {
		templateshttp.NewRoutes(m.svc, m.authz).WithSavedTemplates(m.saved).Mount(r)
	})
}
