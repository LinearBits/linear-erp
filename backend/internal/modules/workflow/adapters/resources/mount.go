package resources

import (
	"github.com/go-chi/chi/v5"
)

// MountRoutes registers the tenant-scoped workflow secret routes.
func (h *HTTP) MountRoutes(r chi.Router) {
	r.Route("/tenants/{tenantId}/secrets", func(sub chi.Router) { h.mountSecretRoutes(sub) })
}
