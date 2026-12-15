package app

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/demorequests"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The demo requests visitors send from the public site ("Talk to sales") wait
// here for a platform operator:
//
//	GET /api/v1/platform/demo-requests        newest first, open ones on top
//	PUT /api/v1/platform/demo-requests/{id}   {"handled": true|false}
//	DELETE /api/v1/platform/demo-requests/{id}   removes spam or a test for good
func mountDemoRequestRoutes(
	router chi.Router,
	cfg platformcfg.Config,
	rdb *redis.Client,
	authMW func(http.Handler) http.Handler,
	pool dbpkg.Pool,
) {
	mw := []func(http.Handler) http.Handler{
		platformhttp.OriginCheckMiddleware(cfg.CORSOrigins),
		authMW,
		platformhttp.ActiveUserMiddleware(),
		platformhttp.TenantScopeMiddleware(nil),
		platformhttp.RequirePlatformSuperUser,
	}
	if cfg.RateLimitPerMin > 0 {
		rl := ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, 1*time.Minute)
		mw = append([]func(http.Handler) http.Handler{rl}, mw...)
	}
	store := demorequests.NewStore(pool)
	router.Route("/api/v1/platform/demo-requests", func(r chi.Router) {
		for _, m := range mw {
			r.Use(m)
		}
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			list, err := store.List(r.Context(), limit)
			if err != nil {
				platformhttp.RespondError(w, r, apperr.Internal("failed to list demo requests", err))
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, list)
		})
		r.Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Handled *bool `json:"handled"`
			}
			if err := platformhttp.DecodeJSON(r, &in); err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}
			if in.Handled == nil {
				platformhttp.RespondError(w, r, apperr.Validation("handled is required"))
				return
			}
			row, err := store.SetHandled(r.Context(), chi.URLParam(r, "id"), tenant.FromContext(r.Context()).UserID, *in.Handled)
			if err != nil {
				if apperr.IsNotFound(err) {
					platformhttp.RespondError(w, r, err)
					return
				}
				platformhttp.RespondError(w, r, apperr.Internal("failed to update the demo request", err))
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, row)
		})
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			if err := store.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
				if apperr.IsNotFound(err) {
					platformhttp.RespondError(w, r, err)
					return
				}
				platformhttp.RespondError(w, r, apperr.Internal("failed to delete the demo request", err))
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"success": true})
		})
	})
}
