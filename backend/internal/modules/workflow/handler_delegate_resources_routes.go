package workflow

import "github.com/go-chi/chi/v5"

// MountResourceRoutes exposes resource sub-routes for handlers.MountCore.
func (h *Handler) MountResourceRoutes(r chi.Router) {
	h.mountResourceRoutes(r)
}

func (h *Handler) mountResourceRoutes(r chi.Router) {
	h.resourceHTTP().MountRoutes(r)
}
