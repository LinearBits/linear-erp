package exporthttp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	exporttypes "github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Routes exposes REST export (CSV/JSON stream) with tenant scope and auth.
type Routes struct {
	exportSvc     exporttypes.ExportService
	authz         plugincaps.AuthorizationPort
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
}

// NewRoutes creates an export HTTP handler gated by authz.
func NewRoutes(exportSvc exporttypes.ExportService, authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{exportSvc: exportSvc, authz: authz}
}

// WithPluginEnabled attaches a per-tenant plugin enablement check so disabled
// modules cannot be exported via POST /api/v1/export.
func (h *Routes) WithPluginEnabled(fn func(ctx context.Context, tenantID, pluginID string) bool) *Routes {
	h.pluginEnabled = fn
	return h
}

type exportRequest struct {
	EntityName string         `json:"entity_name"`
	Format     string         `json:"format"`
	Filters    map[string]any `json:"filters"`
	Columns    []string       `json:"columns"`
}

// Mount registers export routes on the given router (mount at /export).
func (h *Routes) Mount(r chi.Router) {
	r.With(platformhttp.ExportTimeout).Post("/", h.handleExport)
}

func (h *Routes) handleExport(w http.ResponseWriter, r *http.Request) {
	if tenant.FromContext(r.Context()).UserID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("authentication required"))
		return
	}
	var req exportRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	entityName := strings.TrimSpace(req.EntityName)
	if entityName == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("entity_name is required"))
		return
	}
	if len(entityName) > 100 {
		platformhttp.RespondError(w, r, apperr.Validation("entity_name exceeds maximum length of 100 characters"))
		return
	}
	entityKey := entitypolicy.NormalizeRegistryKey(entityName)
	if !entitypolicy.EntityExportSupported(entityName) {
		platformhttp.RespondError(w, r, apperr.BadRequest("unsupported entity: "+entityName))
		return
	}
	logging.SetRequestLogTarget(r.Context(), entityName, "export")

	// Tenant admin wildcards satisfy any export permission, so platform-only
	// entities are gated on the operator role like the generic entity API.
	if entitypolicy.IsPlatformOnly(entityName) && !tenant.FromContext(r.Context()).IsSuperAdmin() {
		platformhttp.RespondError(w, r, apperr.Forbidden("insufficient permissions for export"))
		return
	}
	if h.pluginEnabled != nil {
		if owner := entityPluginOwner(entityName); owner != "" {
			if !h.pluginEnabled(r.Context(), tenant.FromContext(r.Context()).TenantID, owner) {
				platformhttp.RespondError(w, r, apperr.Forbidden("plugin is not enabled for this tenant"))
				return
			}
		}
	}
	if err := plugincaps.CheckEntityPermission(r.Context(), h.authz, entityKey, plugincaps.ActionExport); err != nil {
		platformhttp.RespondError(w, r, apperr.Forbidden("insufficient permissions for export"))
		return
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		platformhttp.RespondError(w, r, apperr.BadRequest("format must be csv or json"))
		return
	}

	ctx := r.Context()
	if req.Filters == nil {
		req.Filters = make(map[string]any)
	}
	// Refused before anything is written: a partial file would look complete.
	rows, limit, err := h.exportSvc.Count(ctx, entityName, req.Filters)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if limit > 0 && rows > limit {
		platformhttp.RespondError(w, r, apperr.PayloadTooLarge(
			fmt.Sprintf("the export has %d rows, more than the %d allowed; narrow it with filters", rows, limit)))
		return
	}

	w.Header().Set("Trailer", "X-Export-Status")
	switch format {
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().
			Set("Content-Disposition", "attachment; filename=\""+platformhttp.SanitizeContentDispositionFilename(entityName)+".csv\"")
		if err := h.exportSvc.ExportCSV(ctx, entityName, req.Filters, req.Columns, w); err != nil {
			// Log the full error server-side; do NOT write it into the CSV stream.
			// Clients detect failures via the X-Export-Status:error trailer.
			logging.InfraEvent(
				ctx, slog.LevelError, "http.export.csv_failed",
				slog.String("entity", entityName),
				logging.ErrorAttr(err),
			)
			// A failure after the header was sent: the file says so at its
			// end (the trailer is not read by browser downloads).
			_, _ = fmt.Fprint(w, "\n# EXPORT INCOMPLETE: the export failed before the last row\n")
			w.Header().Set("X-Export-Status", "error")
			return
		}
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().
			Set("Content-Disposition", "attachment; filename=\""+platformhttp.SanitizeContentDispositionFilename(entityName)+".json\"")
		// A failure leaves the JSON array unclosed, so the file does not parse.
		if err := h.exportSvc.ExportJSON(ctx, entityName, req.Filters, w); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "http.export.json_failed",
				slog.String("entity", entityName),
				logging.ErrorAttr(err),
			)
			w.Header().Set("X-Export-Status", "error")
			return
		}
	}
	w.Header().Set("X-Export-Status", "ok")
}

// entityPluginOwner resolves the plugin ID owning entityName from the CRUD
// service registry first, falling back to registered plugin manifests so
// entities without custom CRUD services are still plugin-gated.
func entityPluginOwner(entityName string) string {
	if owner, ok := crud.DefaultRegistry().ModuleOwner(entityName); ok && owner != "" {
		return owner
	}
	want := entitypolicy.NormalizeEntity(entityName)
	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			if entitypolicy.NormalizeEntity(e.Name) == want {
				return m.ID
			}
		}
	}
	return ""
}
