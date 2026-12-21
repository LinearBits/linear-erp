package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// mountPlatformAdminRoutes registers cross-tenant platform operator endpoints on
// narrow prefixes (/api/v1/platform/logging, /api/v1/platform/dlq,
// /api/v1/platform/plugins).
func mountPlatformAdminRoutes(
	router chi.Router,
	cfg platformcfg.Config,
	rdb *redis.Client,
	authMW func(http.Handler) http.Handler,
	deadLetters deadLetterQueue,
	pool dbpkg.Pool,
	host *pluginkit.Host,
) {
	adminMiddleware := []func(http.Handler) http.Handler{
		platformhttp.OriginCheckMiddleware(cfg.CORSOrigins),
		authMW,
		platformhttp.ActiveUserMiddleware(),
		platformhttp.TenantScopeMiddleware(nil),
		platformhttp.RequirePlatformSuperUser,
	}
	if cfg.RateLimitPerMin > 0 {
		rl := ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, 1*time.Minute)
		adminMiddleware = append([]func(http.Handler) http.Handler{rl}, adminMiddleware...)
	}

	router.Route("/api/v1/platform/logging", func(r chi.Router) {
		for _, mw := range adminMiddleware {
			r.Use(mw)
		}
		platformhttp.MountLoggingRoutes(r)
	})

	router.Route("/api/v1/platform/dlq", func(r chi.Router) {
		for _, mw := range adminMiddleware {
			r.Use(mw)
		}
		mountDeadLetterRoutes(r, deadLetters)
	})

	// be-no-cross-tenant-enablement-view: cross-tenant plugin enablement matrix for
	// platform super-users, with an effective catalogue for a selected tenant.
	router.Route("/api/v1/platform/plugins", func(r chi.Router) {
		for _, mw := range adminMiddleware {
			r.Use(mw)
		}
		r.Get("/enablement", handlePluginEnablementMatrix(pool, host))
	})
}

// PluginEnablementRow is one row of the cross-tenant enablement matrix.
type PluginEnablementRow struct {
	TenantID   string `json:"tenant_id"`
	ModuleCode string `json:"module_code"`
	Enabled    bool   `json:"enabled"`
}

type tenantPluginEnablementRow struct {
	PluginEnablementRow
	PluginID  string `json:"plugin_id"`
	Title     string `json:"title"`
	CanToggle bool   `json:"can_toggle"`
}

// handlePluginEnablementMatrix serves the stored cross-tenant matrix, or the
// effective tenant app catalogue when tenant_id is supplied. Both paths use the
// surrounding platform super-user middleware.
func handlePluginEnablementMatrix(pool dbpkg.Pool, host *pluginkit.Host) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if pool == nil {
			platformhttp.RespondError(w, r, apperr.ServiceUnavailable("database not configured"))
			return
		}
		if query := r.URL.Query(); query.Has("tenant_id") {
			tenantID, err := uuid.Parse(query.Get("tenant_id"))
			if err != nil {
				platformhttp.RespondError(w, r, apperr.BadRequest("tenant_id must be a UUID"))
				return
			}
			catalogue, err := tenantPluginEnablement(r.Context(), pool, host, tenantID.String())
			if err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, catalogue)
			return
		}
		const q = `
			SELECT tm.tenant_id, m.code AS module_code,
			       bool_or(tm.enabled) AS enabled
			  FROM tenant_modules tm
			  JOIN modules m ON m.id = tm.module_id
			 WHERE m.code IS NOT NULL AND m.code <> ''
			   AND m.deleted_at IS NULL
			   AND tm.deleted_at IS NULL
			   AND tm.company_id IS NULL
			   AND COALESCE(tm.status, 'active') = 'active'
			 GROUP BY tm.tenant_id, m.code
			 ORDER BY tm.tenant_id, m.code`
		rows, err := pool.Query(r.Context(), q)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to query enablement matrix", err))
			return
		}
		defer rows.Close()
		out := []PluginEnablementRow{}
		for rows.Next() {
			var row PluginEnablementRow
			if err := rows.Scan(&row.TenantID, &row.ModuleCode, &row.Enabled); err != nil {
				platformhttp.RespondError(w, r, apperr.Internal("failed to scan enablement row", err))
				return
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			platformhttp.RespondError(w, r, apperr.Internal("failed to read enablement matrix", err))
			return
		}
		platformhttp.RespondJSON(w, http.StatusOK, out)
	}
}

func tenantPluginEnablement(ctx context.Context, pool dbpkg.Pool, host *pluginkit.Host, tenantID string) ([]tenantPluginEnablementRow, error) {
	if host == nil {
		return nil, apperr.ServiceUnavailable("plugin service is not fully wired")
	}
	var moduleCodes []string
	err := pool.QueryRow(ctx, `
		SELECT ARRAY(SELECT code FROM modules WHERE deleted_at IS NULL AND code <> '')
		  FROM tenants WHERE id = $1 AND deleted_at IS NULL`, tenantID).Scan(&moduleCodes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("Tenant", tenantID)
	}
	if err != nil {
		return nil, apperr.Internal("failed to read tenant plugin catalogue", err)
	}
	stored, err := queryEnabledPlugins(ctx, pool, tenantID)
	if err != nil {
		return nil, apperr.Internal("failed to query tenant plugin enablement", err)
	}
	backed := make(map[string]bool, len(moduleCodes))
	for _, code := range moduleCodes {
		backed[code] = true
	}
	manifests := pluginkit.FilterManifestsBySurface(host.Manifests(), "tenant")
	catalogue := make([]tenantPluginEnablementRow, 0, len(manifests))
	for _, manifest := range manifests {
		code := pluginkit.ModuleCodeFor(manifest.ID)
		catalogue = append(catalogue, tenantPluginEnablementRow{
			PluginEnablementRow: PluginEnablementRow{
				TenantID:   tenantID,
				ModuleCode: code,
				Enabled:    pluginkit.ShopModuleEnabledForTenant(manifest, stored),
			},
			PluginID:  manifest.ID,
			Title:     manifest.Title,
			CanToggle: backed[code] && pluginkit.CanToggleShopModule(manifest),
		})
	}
	return catalogue, nil
}
