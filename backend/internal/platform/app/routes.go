package app

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// authenticatedRouteDeps holds handlers and config needed to mount authenticated API routes.
type authenticatedRouteDeps struct {
	funcHandler            *adaptershttp.FunctionHandler
	entityHandler          *adaptershttp.EntityHandler
	integrationsHandler    *adaptershttp.IntegrationsHandler
	filesHandler           *platformhttp.FilesHandler
	wsHub                  *adaptershttp.WSHub
	jwtMgr                 *platformauth.JWTManager
	sessionResolver        platformhttp.SessionClaimsResolver
	tenantSecurity         platformhttp.TenantSecuritySource
	corsOrigins            []string
	moduleRegistry         *ModuleRegistry
	queries                *dbgen.Queries
	rdb                    *redis.Client
	dbPool                 dbpkg.Pool
	functionRateLimitRPM   map[string]int
	pluginsHandler         *pluginsHandler
	bootstrapHandler       *bootstrapHandler
	pluginHost             *pluginkit.Host
	pluginEnablementReader pluginkit.EnablementReader
	moduleServices         *ModuleServices
	impersonationAudit     *platformhttp.ImpersonationAuditWriter
}

// mountAuthenticatedRoutes mounts auth, functions, entities, export, integrations, files, WebSocket,
// and module-specific routes on r. Call after applying auth/tenant middleware.
func mountAuthenticatedRoutes(r chi.Router, d *authenticatedRouteDeps) error {
	// Idempotency-Key replay protection for writes; wraps the route timeout so
	// a timed-out attempt (5xx) is released instead of stored.
	idempotency := platformhttp.IdempotencyMiddleware(d.rdb, d.dbPool)
	// /functions — enforce JSON content type + per-function rate limits for
	// expensive operations (AI, export, backup) + function-specific timeouts.
	r.Route("/functions", func(r chi.Router) {
		r.Use(platformhttp.RequireJSONContentType)
		r.Use(ratelimit.FunctionRateLimitMiddleware(d.rdb, d.functionRateLimitRPM))
		// With, not Use: these read {fn}, which chi resolves only after routing.
		d.funcHandler.Mount(r.With(
			platformhttp.SkipIdempotencyForReadOnlyFunctions(d.funcHandler.IsReadOnly, idempotency),
			platformhttp.FunctionRouteTimeout,
		))
	})

	// /entities — enforce JSON content type + CRUD timeout.
	r.Route("/entities", func(r chi.Router) {
		r.Use(platformhttp.RequireJSONContentType)
		r.Use(idempotency)
		r.Use(platformhttp.CRUDTimeout)
		d.entityHandler.Mount(r)
	})

	r.Group(func(sub chi.Router) {
		sub.Use(platformhttp.ModuleContextMiddleware("integrations"))
		sub.Mount("/integrations/core", d.integrationsHandler.Routes())
	})
	// Uploads are open to every staff role (logos, product pictures, receipts,
	// attachments), so the bound on storage is per user: 120 files in 10 minutes.
	r.With(ratelimit.IntegrationUserRateLimitMiddleware(d.rdb, 120, 10*time.Minute, "upload")).
		Post("/files", d.filesHandler.HandleUpload)

	// /plugins — installed-plugin catalogue with per-tenant enablement.
	if d.pluginsHandler != nil {
		r.Route("/plugins", func(r chi.Router) {
			d.pluginsHandler.Mount(r)
		})
	}

	// /bootstrap — consolidated shell context (modules + tenant modules + plugin summaries).
	if d.bootstrapHandler != nil {
		r.Route("/bootstrap", func(r chi.Router) {
			d.bootstrapHandler.Mount(r)
		})
	}

	mountRealtimeRoutes(r, d)
	return mountFeatureModuleRoutes(r, d)
}

// mountPublicModuleRoutes mounts module-specific REST routes that do NOT require
// authentication but are still tenant-scoped. Each module's RegisterPublicRoutes
// must declare matching prefixes in manifest PublicRoutes so PluginGatingMiddleware
// and mount-time gates can resolve owners (see validatePublicRouteReconciliation).
func mountPublicModuleRoutes(r chi.Router, d *authenticatedRouteDeps) error {
	var mountErr error
	for _, m := range d.moduleRegistry.modules {
		moduleName := m.Name()
		r.Group(func(sub chi.Router) {
			if mountErr != nil {
				return
			}
			sub.Use(platformhttp.ModuleContextMiddleware(moduleName))
			mountErr = runModuleMountHook(moduleName, "RegisterPublicRoutes", "public", "/api/v1/public", func() {
				m.RegisterPublicRoutes(sub)
			})
		})
		if mountErr != nil {
			return mountErr
		}
	}
	return nil
}

// defaultExpensiveFunctionLimits defines built-in /functions/{fn} caps (requests per minute).
// [platformcfg.Config.FunctionRateLimitRPM] merges over these at startup.
func defaultExpensiveFunctionLimits() map[string]int {
	return map[string]int{
		"processSaleTransaction": 100000,
		// Public registration/invitation: strictly limited to prevent bot abuse.
		"publicRegisterCustomer":  5,
		"acceptInvitation":        10,
		"validateInvitationToken": 60,
		// Auth: password-reset and PIN/badge endpoints are brute-force targets.
		"sendPasswordResetEmail":  5,
		"resetUserPassword":       5,
		"requestPasswordReset":    5,
		"resetPasswordWithToken":  5,
		"verifyEmail":             10,
		"resendVerificationEmail": 5,
		// Public signup helper: cheap uniqueness check, but still bot-facing.
		"checkTenantHostAvailability": 30,
		"verifyEmployeePIN":           20,
		"verifyManagerCredentials":    20,
	}
}

func mergeFunctionRateLimits(base map[string]int, overrides map[string]int) map[string]int {
	out := make(map[string]int, len(base)+len(overrides))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overrides {
		if v > 0 {
			out[k] = v
		}
	}
	return out
}
