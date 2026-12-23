package app

import (
	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func mountRealtimeRoutes(r chi.Router, d *authenticatedRouteDeps) {
	r.With(platformhttp.ModuleContextMiddleware("realtime")).
		Get("/ws", adaptershttp.HandleWebSocketWithSession(d.wsHub, d.jwtMgr, d.queries, d.corsOrigins, d.sessionResolver, d.tenantSecurity))
	r.With(platformhttp.ModuleContextMiddleware("realtime")).
		Post("/ws/ticket", platformhttp.HandleIssueWSTicket)
}
