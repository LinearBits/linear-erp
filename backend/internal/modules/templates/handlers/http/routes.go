package templateshttp

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	templatetypes "github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type Routes struct {
	svc   templatetypes.Service
	authz plugincaps.AuthorizationPort
}

// NewRoutes returns the template routes gated by authz.
func NewRoutes(svc templatetypes.Service, authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, authz: authz}
}

// Mount serves printing (anyone who may view the document), the standard
// layout and validation (template designers, template:view) and partials
// (template:view to read, template:edit to write).
func (h *Routes) Mount(r chi.Router) {
	// The document's own view permission is checked by the service.
	r.Post("/render", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		LogModule: "templates", LogAction: "render",
		Auth: h.authz,
	}, func(ctx context.Context, req templatetypes.RenderDocumentRequest) (any, error) {
		return h.svc.RenderDocument(ctx, req)
	}))
	r.Get("/standard", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "template", Action: plugincaps.ActionView,
		LogModule: "templates", LogAction: "standard",
		Auth: h.authz,
	}, func(context.Context, *http.Request) (any, error) {
		return map[string]any{"content": h.svc.StandardTemplate()}, nil
	}))
	r.Post("/preview", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "template", Action: plugincaps.ActionView,
		LogModule: "templates", LogAction: "preview",
		Auth: h.authz,
	}, func(ctx context.Context, req struct {
		Category string `json:"category"`
		Content  string `json:"content"`
	}) (any, error) {
		return h.svc.PreviewContent(ctx, req.Category, req.Content)
	}))
	r.Post("/validate", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "template", Action: plugincaps.ActionView,
		LogModule: "templates", LogAction: "validate",
		Auth: h.authz,
	}, func(_ context.Context, req struct {
		Content string `json:"content"`
	}) (any, error) {
		if err := h.svc.ValidateContent(req.Content); err != nil {
			//nolint:nilerr // validation endpoint reports invalid content in payload
			return map[string]any{"valid": false, "error": err.Error()}, nil
		}
		return map[string]any{"valid": true}, nil
	}))
	r.Get("/partials", h.handleListPartials)
	r.Post("/partials", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "template", Action: plugincaps.ActionEdit,
		LogModule: "templates", LogAction: "upsert_partial",
		Auth: h.authz,
	}, func(ctx context.Context, partial templateengine.TemplatePartial) (any, error) {
		scope := tenant.FromContext(ctx)
		partial.TenantID = scope.TenantID
		partial.CompanyID = scope.CompanyID
		if err := h.svc.UpsertPartial(ctx, partial); err != nil {
			return nil, err
		}
		return partial, nil
	}))
}

func (h *Routes) handleListPartials(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "templates", "list_partials")
	if err := h.authz.CheckPermission(r.Context(), "template", plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	scope := tenant.FromContext(r.Context())
	partials, err := h.svc.ListPartials(r.Context(), scope.TenantID, scope.CompanyID)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if partials == nil {
		partials = []templateengine.TemplatePartial{}
	}
	platformhttp.RespondJSONWithMeta(w, http.StatusOK, partials, map[string]any{"total": len(partials)})
}
