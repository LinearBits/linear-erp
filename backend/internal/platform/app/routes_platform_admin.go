package app

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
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
	// platform super-users. Returns {tenant_id, module_code, enabled} rows so ops
	// can audit which plugins each tenant has toggled without logging into each tenant.
	router.Route("/api/v1/platform/plugins", func(r chi.Router) {
		for _, mw := range adminMiddleware {
			r.Use(mw)
		}
		r.Get("/enablement", handlePluginEnablementMatrix(pool))
	})
}

// PluginEnablementRow is one row of the cross-tenant enablement matrix.
type PluginEnablementRow struct {
	TenantID   string `json:"tenant_id"`
	ModuleCode string `json:"module_code"`
	Enabled    bool   `json:"enabled"`
}

// handlePluginEnablementMatrix returns a handler that queries the cross-tenant
// plugin enablement state from tenant_modules. Only platform super-users may call
// this endpoint (enforced by the surrounding adminMiddleware chain).
func handlePluginEnablementMatrix(pool dbpkg.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if pool == nil {
			platformhttp.RespondError(w, r, apperr.ServiceUnavailable("database not configured"))
			return
		}
		const q = `
			SELECT tm.tenant_id, m.code AS module_code,
			       bool_or(tm.enabled) AS enabled
			  FROM tenant_modules tm
			  JOIN modules m ON m.id = tm.module_id
			 WHERE m.code IS NOT NULL AND m.code <> ''
			   AND m.deleted_at IS NULL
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
