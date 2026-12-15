// Package observability exposes database performance and schema health endpoints
// consumed by the frontend Supabase-ported observability components:
//
//   - GET /api/v1/observability/query-performance
//   - GET /api/v1/observability/query-insights
//   - GET /api/v1/observability/index-suggestions
package observability

import (
	obsservice "github.com/LinearBits/linear-erp/internal/modules/observability/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// ObservabilityModule registers the /observability/* routes.
type ObservabilityModule struct {
	deps pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

func NewModule(deps pluginkit.ServiceDeps) *ObservabilityModule {
	return &ObservabilityModule{
		deps: deps,
	}
}

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *ObservabilityModule) Name() string { return "observability" }

func (m *ObservabilityModule) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "observability")
	handler := obsservice.NewObservabilityHandler(m.deps)
	r.Mount("/observability", handler.Routes())
}
