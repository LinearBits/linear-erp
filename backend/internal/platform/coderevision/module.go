package coderevision

import (
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	"github.com/go-chi/chi/v5"
)

// Module mounts generic code revision APIs under /api/v1/code-revisions.
type Module struct {
	pluginkit.NoOpMethods
	handler *Handler
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	handler := NewHandler(deps.DB, deps.Audit, deps.TxMgr).
		WithAuthz(pluginkit.AuthorizationFromRegistry(deps.Registry))
	mod := &Module{handler: handler}
	return mod
}

func init() {
	pluginkit.RegisterModule(coderevisionManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *Module) Name() string { return "coderevision" }

func (m *Module) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "coderevision")
	router.Route("/code-revisions", func(sub chi.Router) {
		m.handler.Mount(sub)
	})
}
