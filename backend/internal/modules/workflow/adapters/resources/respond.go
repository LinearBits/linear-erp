package resources

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// Every resource endpoint answers the same way: a single resource is the bare
// object, a collection is {<plural>: [...]} (never null), a delete is {id},
// and a missing resource is a 404 that names its kind.

// call is one resource request: who may make it, what a not-found refers to
// and the status of a success.
type call struct {
	allow    func(*http.Request) error
	resource string
	status   int
}

// respond checks the permission, runs the operation and writes its result.
func respond[T any](h *HTTP, w http.ResponseWriter, r *http.Request, c call, run func(context.Context) (T, error)) {
	if err := c.allow(r); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	out, err := run(r.Context())
	if err != nil {
		if h.deps.ErrNotFound != nil && errors.Is(err, h.deps.ErrNotFound) {
			err = apperr.NotFoundMsg(c.resource + " not found")
		}
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, c.status, out)
}

// view answers a read of the named kind of resource.
func view[T any](h *HTTP, w http.ResponseWriter, r *http.Request, resource string, load func(context.Context) (T, error)) {
	respond(h, w, r, call{allow: h.deps.AuthView, resource: resource, status: http.StatusOK}, load)
}

// list answers a collection read under the given key.
func list[T any](h *HTTP, w http.ResponseWriter, r *http.Request, key string, load func(context.Context) ([]T, error)) {
	view(h, w, r, key, func(ctx context.Context) (map[string][]T, error) {
		items, err := load(ctx)
		if err != nil {
			return nil, err
		}
		if items == nil {
			items = []T{}
		}
		return map[string][]T{key: items}, nil
	})
}

// write answers a create or update that takes a JSON body.
func write[B, T any](h *HTTP, w http.ResponseWriter, r *http.Request, resource string, status int, apply func(context.Context, B) (T, error)) {
	respond(h, w, r, call{allow: h.deps.AuthEdit, resource: resource, status: status}, func(ctx context.Context) (T, error) {
		var body B
		if err := h.deps.DecodeJSON(r, &body); err != nil {
			var zero T
			return zero, err
		}
		return apply(ctx, body)
	})
}

// remove answers a delete with the id of the removed resource.
func remove(h *HTTP, w http.ResponseWriter, r *http.Request, resource string, del func(context.Context, string) error) {
	respond(h, w, r, call{allow: h.deps.AuthEdit, resource: resource, status: http.StatusOK}, func(ctx context.Context) (map[string]string, error) {
		id := chi.URLParam(r, "id")
		return map[string]string{"id": id}, del(ctx, id)
	})
}

func pathID(r *http.Request) string {
	return chi.URLParam(r, "id")
}
