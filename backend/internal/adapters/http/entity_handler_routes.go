package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *EntityHandler) Mount(r chi.Router) {
	r.Route("/{entityName}", func(r chi.Router) {
		r.Use(h.entityLogTargetMiddleware)
		r.Use(h.validateEntityName)
		r.Use(h.validateEntitySupport)
		r.Use(h.pluginGate)

		read := h.entityPermission(plugincaps.ActionView, validateEntityReadScope)
		create := h.entityPermission(plugincaps.ActionCreate, validateEntityWriteScope)
		edit := h.entityPermission(plugincaps.ActionEdit, validateEntityWriteScope)
		del := h.entityPermission(plugincaps.ActionDelete, validateEntityWriteScope)
		writable := h.requireGenericEntityWrite

		r.With(read).Get("/", h.handleList)
		r.With(read).Post("/list", h.handleList)
		r.With(read).Get("/schema", h.handleSchema)
		r.With(read).Get("/lifecycle", h.handleLifecyclePolicy)
		r.With(read).Post("/filter", h.handleFilter)
		r.With(read).Post("/search", h.handleSearch)
		// Static bulk/collection routes before /{id} so chi does not treat
		// "bulk-delete" / "bulk-create" as entity ids.
		r.With(create, writable).Post("/", h.handleCreate)
		r.With(create, writable).Post("/bulk-create", h.handleBulkCreate)
		r.With(edit, writable).Post("/bulk-update", h.handleBulkUpdate)
		r.With(del, writable).Post("/bulk-delete", h.handleBulkDelete)
		r.With(read).Get("/{id}/revisions", h.handleListRevisions)
		// A rollback rewrites the row like an update, so it is a generic write.
		r.With(edit, writable).Post("/{id}/rollback/{revisionId}", h.handleRollback)
		r.With(read).Get("/{id}", h.handleGet)
		r.With(edit, writable).Put("/{id}", h.handleUpdate)
		r.With(edit, writable).Patch("/{id}", h.handleUpdate)
		r.With(del, writable).Delete("/{id}", h.handleDelete)
		// Lifecycle actions are generic writes too: a ReadOnly entity's
		// domain service owns them (voiding a sale must reverse stock and
		// ledger, which a status flip cannot).
		r.With(edit, writable).Post("/{id}/archive", h.handleArchive)
		r.With(edit, writable).Post("/{id}/restore", h.handleRestore)
		r.With(edit, writable).Post("/{id}/void", h.handleVoid)
	})
}

func (h *EntityHandler) requireGenericEntityWrite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := entityaccess.CheckGenericWrite(h.resolveEntity(r)); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// pluginGate rejects a request for an entity whose owning plugin is disabled for
// the current tenant. It mirrors the per-function gate on the /functions handler:
// the generic /entities API is mounted once rather than per-plugin, so a disabled
// plugin's entities would otherwise remain fully CRUD-able. Entities with no
// owning plugin (host miss — core/legacy entities), platform/setup-admin sessions
// (empty tenant), and an unconfigured handler (nil host) all pass through. Core
// plugins are always enabled, so their entities are never blocked here.
func (h *EntityHandler) pluginGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.pluginHost == nil {
			next.ServeHTTP(w, r)
			return
		}
		owner, ok := h.resolveEntityPluginOwner(chi.URLParam(r, "entityName"))
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		ctx = logging.WithModule(ctx, owner)
		r = r.WithContext(ctx)
		scope := tenant.FromContext(ctx)
		tenantID := scope.TenantID
		if tenantID == "" {
			// An empty tenant is only legitimate for platform super/setup admins
			// acting cross-tenant, for whom per-tenant enablement is meaningless.
			// Assert that explicitly so a future routing change can't let a normal
			// user reach a disabled plugin's entities with an empty tenant
			// (entityPermission enforces the same invariant downstream).
			if scope.IsSuperAdmin() || scope.IsSetupAdmin() {
				next.ServeHTTP(w, r)
				return
			}
			platformhttp.RespondError(w, r, apperr.Forbidden("tenant context required"))
			return
		}
		on, err := h.pluginHost.IsModuleEnabled(ctx, h.enabled, tenantID, owner)
		if err != nil {
			observability.RecordPluginGate(owner, "error")
			platformhttp.RespondError(w, r, apperr.ToHTTPError(err))
			return
		}
		if !on {
			observability.RecordPluginGate(owner, "blocked")
			platformhttp.RespondError(w, r, apperr.ForbiddenWithCode(
				apperr.ErrCodePluginNotEnabled,
				fmt.Sprintf("plugin %q is not enabled for this tenant", owner),
			))
			return
		}
		observability.RecordPluginGate(owner, "allowed")
		next.ServeHTTP(w, r)
	})
}

// resolveEntityPluginOwner resolves the plugin ID that owns an entity for
// enablement gating. The manifest host is authoritative; when it misses (legacy
// hand-wired CRUD registrations), fall back to crud.EntityConfig.Module.
func (h *EntityHandler) resolveEntityPluginOwner(entityName string) (string, bool) {
	if h.pluginHost != nil {
		if owner, ok := h.pluginHost.EntityOwner(entityName); ok {
			return owner, true
		}
	}
	reg := h.registry
	if reg == nil {
		reg = crud.DefaultRegistry()
	}
	return reg.ModuleOwner(entityName)
}

// entityPermission returns middleware that checks RBAC permissions and tenant/company
// scope before allowing the request through to the handler.
func (h *EntityHandler) entityPermission(
	action string,
	scopeValidator func(context.Context, string) error,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			entity := chi.URLParam(r, "entityName")
			if !h.checkPermission(r, entity, action) {
				platformhttp.RespondError(w, r, apperr.Forbidden("insufficient permissions"))
				return
			}

			// Defensive tenant assertion: non-admin callers must have a TenantID in context.
			// This guards against misconfigured routes that bypass HostTenantMiddleware or
			// TenantScopeMiddleware, which would otherwise silently expose all tenants' data.
			ctx := r.Context()
			if err := entityaccess.RequireTenant(ctx); err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}

			if err := scopeValidator(ctx, entity); err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}
			logPlatformAdminAccess(ctx, entity, action)
			next.ServeHTTP(w, r)
		})
	}
}

func logPlatformAdminAccess(ctx context.Context, entity string, action string) {
	scope := tenant.FromContext(ctx)
	if !tenant.IsPlatformAdminRole(scope.Role) {
		return
	}

	// Case 1: Impersonated access (acting within a tenant context)
	if scope.ImpersonatorID != "" {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "authz.platform_admin.impersonated_access",
			slog.String("entity", entity),
			slog.String("action", string(action)),
			slog.String("tenant_id", scope.TenantID),
			slog.String("admin_id", scope.ImpersonatorID),
		)
		return
	}

	// Case 2: Unscoped access (acting on global data or cross-tenant without a specific target)
	if strings.TrimSpace(scope.TenantID) == "" && strings.TrimSpace(scope.CompanyID) == "" {
		logging.InfraEvent(
			ctx, platformAdminUnscopedAccessLevel(entity, action), "authz.platform_admin.unscoped_access",
			slog.String("entity", entity),
			slog.String("action", string(action)),
			slog.String("user_id", strings.TrimSpace(scope.UserID)),
		)
	}
}

func platformAdminUnscopedAccessLevel(entity string, action string) slog.Level {
	if action != plugincaps.ActionView {
		return slog.LevelWarn
	}
	behavior := entitypolicy.GetBehavior(entity)
	if behavior.Global || (!behavior.TenantScoped && !behavior.CompanyScoped) {
		return slog.LevelInfo
	}
	return slog.LevelWarn
}

func (h *EntityHandler) Routes() http.Handler {
	r := chi.NewRouter()
	h.Mount(r)
	return r
}

func (h *EntityHandler) resolveEntity(r *http.Request) string {
	return chi.URLParam(r, "entityName")
}

func (h *EntityHandler) checkPermission(r *http.Request, entity string, action string) bool {
	return entityaccess.CheckPermission(r.Context(), h.auth, entity, action) == nil
}

// AssertSecureWiring fails when plugin gating was not attached (a nil plugin
// host).
func (h *EntityHandler) AssertSecureWiring() error {
	if h.pluginHost == nil {
		return fmt.Errorf("entity handler: plugin host required for entity gating")
	}
	return nil
}

// --- Middleware ---

func (h *EntityHandler) entityLogTargetMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entity := chi.URLParam(r, "entityName")
		action := inferEntityAction(r)
		logging.SetRequestLogTarget(r.Context(), entity, action)
		if rid := strings.TrimSpace(chi.URLParam(r, "id")); rid != "" {
			logging.SetRequestLogResourceKeys(r.Context(), rid, "")
		}
		next.ServeHTTP(w, r)
	})
}

func (h *EntityHandler) validateEntityName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entity := chi.URLParam(r, "entityName")
		if entity == "" || len(entity) > maxEntityNameLen || !safeIdentifier.MatchString(entity) {
			platformhttp.RespondError(w, r, apperr.BadRequest("invalid entity name"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *EntityHandler) validateEntitySupport(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := entityaccess.CheckSupported(chi.URLParam(r, "entityName")); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guardImportBatchDelete applies the import-batch delete rule to a record a
// bulk delete is about to remove.
func (h *EntityHandler) guardImportBatchDelete(ctx context.Context, entity, id string) error {
	if entitypolicy.NormalizeEntity(entity) == "importhistory" {
		return nil
	}
	row, err := h.repo.Get(ctx, entity, id)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "entity.import_batch_guard.get_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "EntityHandler.guardImportBatchDelete"),
			slog.String(logging.FieldFailureStep, "get"),
			slog.String("entity", entity),
			slog.String("entity_id", id),
		)
		return err
	}
	return h.access().CheckImportBatchDelete(ctx, entity, row)
}
