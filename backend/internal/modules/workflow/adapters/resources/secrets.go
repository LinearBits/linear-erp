package resources

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

type secretBody struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (h *HTTP) mountSecretRoutes(r chi.Router) {
	r.Get("/", h.listSecrets)
	r.Post("/", h.createSecret)
	r.Get("/{id}", h.getSecret)
	r.Put("/{id}", h.updateSecret)
	r.Delete("/{id}", h.deleteSecret)
}

func (h *HTTP) listSecrets(w http.ResponseWriter, r *http.Request) {
	list(h, w, r, "secrets", func(ctx context.Context) ([]Secret, error) {
		return h.deps.ListSecrets(pagination.WithQuery(ctx, r.URL.Query()))
	})
}

func (h *HTTP) createSecret(w http.ResponseWriter, r *http.Request) {
	write(h, w, r, "secret", http.StatusCreated, func(ctx context.Context, body secretBody) (*Secret, error) {
		return h.deps.CreateSecret(ctx, body.Name, body.Value)
	})
}

func (h *HTTP) getSecret(w http.ResponseWriter, r *http.Request) {
	view(h, w, r, "secret", func(ctx context.Context) (*Secret, error) {
		return h.deps.GetSecret(ctx, pathID(r))
	})
}

func (h *HTTP) updateSecret(w http.ResponseWriter, r *http.Request) {
	write(h, w, r, "secret", http.StatusOK, func(ctx context.Context, body secretBody) (*Secret, error) {
		return h.deps.UpdateSecret(ctx, pathID(r), body.Name, body.Value)
	})
}

func (h *HTTP) deleteSecret(w http.ResponseWriter, r *http.Request) {
	remove(h, w, r, "secret", h.deps.DeleteSecret)
}
