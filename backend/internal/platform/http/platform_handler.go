package http

import (
	"context"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// platformSuperuserCrossTenantEntities are tenant-scoped entities a cross-tenant
// platform operator may read/write without X-Tenant-ID (cross-tenant aggregation).
// Keep in sync with platform admin pages that list/filter without tenant filters
// (SecurityAudit, PlatformBilling, Announcements, etc.).
var platformSuperuserCrossTenantEntities = map[string]bool{
	"auditlog":         true,
	"systemsetting":    true,
	"subscriptionplan": true,
	"announcement":     true,
}

var (
	tenantLookupResults = newTenantLookupCache(tenantCacheTTL, maxTenantCacheEntries)
)

const (
	tenantCacheTTL        = defaultMiddlewareCacheTTL
	maxTenantCacheEntries = 50_000
)

// TenantSummary carries public tenant fields for platform directory responses.
type TenantSummary = entitystore.TenantSummary

// TenantLookup reports whether a tenant exists.
type TenantLookup = entitystore.TenantLookup

// TenantDirectory backs tenant validation middleware and platform tenant listing.
type TenantDirectory = entitystore.TenantDirectory

func resolveTenantLookup(ctx context.Context, queries TenantLookup, tenantID string) (bool, error) {
	now := time.Now()
	if entry, found := tenantLookupResults.lookup(tenantID, now); found {
		return entry.allowed, nil
	}
	if queries == nil {
		return false, nil
	}

	var tid pgtype.UUID
	if err := tid.Scan(tenantID); err != nil {
		return false, apperr.BadRequest("invalid tenant id")
	}
	exists, err := queries.TenantExists(ctx, tid)
	if err != nil {
		return false, err
	}

	tenantLookupResults.store(tenantID, exists, now)
	return exists, nil
}

func withTenantScope(ctx context.Context, scope tenant.Scope, tenantID string) context.Context {
	scope.TenantID = tenantID
	ctx = tenant.WithScope(ctx, scope)
	return logging.WithTenantID(ctx, tenantID)
}

// RequirePlatformSuperUser returns 403 if the request scope is not a cross-tenant platform admin.
// Must be placed after AuthMiddleware and TenantScopeMiddleware.
func RequirePlatformSuperUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if !scope.IsPlatformSuperUser() {
			RespondError(w, r, apperr.Forbidden("platform admin access required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authPathsWithoutTenant are auth identity endpoints that operate on the current user
// and do not need tenant context. Platform admins (empty tenant in JWT) can call these
// immediately after login before selecting a tenant.
var authPathsWithoutTenant = map[string]bool{
	"/ws":      true,
	"/auth/me": true, "/auth/refresh": true, "/auth/logout": true, "/auth/change-password": true,
	"/auth/session-policy":      true,
	"/auth/permission-revision": true,
	"/auth/handoff":             true,
	// The caller's own shell context (roles, companies, permissions): a
	// self-signup account loads it before it has a workspace to onboard.
	"/bootstrap/context":                true,
	"/functions/publicRegisterCustomer": true, "/functions/publicregistercustomer": true,
	"/functions/validateInvitationToken": true, "/functions/validateinvitationtoken": true,
	"/functions/acceptInvitation": true, "/functions/acceptinvitation": true,
	"/functions/provisionNewTenant":          true,
	"/functions/checkTenantHostAvailability": true,
	"/functions/checktenanthostavailability": true,
	"/functions/requestPasswordReset":        true,
	"/functions/requestpasswordreset":        true,
	"/functions/resetPasswordWithToken":      true,
	"/functions/resetpasswordwithtoken":      true,
	"/functions/verifyEmail":                 true,
	"/functions/verifyemail":                 true,
	"/functions/resendVerificationEmail":     true,
	"/functions/resendverificationemail":     true,
	"/functions/getUserCompanies":            true,
	"/functions/getUserRoles":                true,
	"/functions/getSetupAdminEligibility":    true,
	"/functions/setupAdmin":                  true,
	"/entities/Tenant":                       true,
	"/entities/Company":                      true,
	"/entities/UserRole":                     true,
	"/entities/Module":                       true,
	"/entities/TenantModule":                 true,
	"/entities/UserSession":                  true,
	"/entities/Role":                         true,
}

// platformSuperuserRoutesWithoutTenant are URLs where a cross-tenant platform admin may proceed without X-Tenant-ID.
// Only endpoints that deliberately do not need injected tenant scope (handler enforces semantics).
var platformSuperuserRoutesWithoutTenant = map[string]bool{
	"/functions/getPlatformUsers": true,
	"/functions/getplatformusers": true,
	// Platform-admin curated page functions — cross-tenant by design.
	"/functions/getSystemHealth":              true,
	"/functions/getsystemhealth":              true,
	"/functions/getPlatformMetricsSummary":    true,
	"/functions/getplatformmetricssummary":    true,
	"/functions/getPlatformTenants":           true,
	"/functions/getplatformtenants":           true,
	"/functions/getPlatformDeletedWorkspaces": true,
	"/functions/getplatformdeletedworkspaces": true,
	"/functions/getPlatformAuditLogs":         true,
	"/functions/getplatformauditlogs":         true,
	"/functions/getPlatformAccessRows":        true,
	"/functions/getplatformaccessrows":        true,
	// The plan functions refuse a tenant scope (billing operatorOnly), so
	// they can only ever run here.
	"/functions/platformListPlans": true,
	"/functions/platformlistplans": true,
	"/functions/platformSavePlan":  true,
	"/functions/platformsaveplan":  true,
	// Catalogue read is tenant-agnostic for cross-tenant operators (empty tenant → defaults).
	"/plugins":                         true,
	"/observability/query-insights":    true,
	"/observability/query-performance": true,
	"/observability/index-suggestions": true,
}

func isPlatformLogicAPIPath(pathNorm string) bool {
	return strings.HasPrefix(pathNorm, "/workflow/platform/logic") ||
		strings.HasPrefix(pathNorm, "/workflow/platform/workflow") ||
		strings.HasPrefix(pathNorm, "/workflow/platform/feature-flags")
}

func isNilTenantTarget(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// RequireTenantContext requires X-Tenant-ID when scope has no tenant (platform admin on tenant-scoped routes).
// Validates the tenant exists and sets scope.TenantID in context.
// Must be placed after AuthMiddleware and TenantScopeMiddleware.
func RequireTenantContext(queries TenantLookup) func(http.Handler) http.Handler {
	if isNilTenantTarget(queries) {
		queries = nil
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "" {
				next.ServeHTTP(w, r)
				return
			}
			route := classifyTenantRoute(r.URL.Path)
			if route.allowsWithoutTenant(scope) {
				next.ServeHTTP(w, r)
				return
			}

			// Non-platform users must always carry tenant_id in token claims.
			// Do not allow tenant context injection via header for regular users.
			if !scope.IsPlatformSuperUser() {
				logging.InfraEvent(
					r.Context(),
					slog.LevelWarn,
					"platform.http.tenant_context_missing",
					slog.String(logging.FieldFailureLocation, "platform.http.RequireTenantContext"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
					slog.String("path", route.path),
					slog.String("user_id", scope.UserID),
					slog.String("role", scope.Role),
				)
				RespondError(w, r, apperr.Unauthorized("tenant context required"))
				return
			}
			tenantID := tenant.SanitizeID(strings.TrimSpace(r.Header.Get("X-Tenant-ID")))
			if tenantID == "" {
				RespondError(w, r, tenant.MissingTenantScopeError("platform request"))
				return
			}
			allowed, err := resolveTenantLookup(r.Context(), queries, tenantID)
			if err != nil {
				if apperr.IsBadRequest(err) {
					RespondError(w, r, err)
					return
				}
				RespondError(w, r, apperr.Internal("failed to resolve tenant", err))
				return
			}
			if !allowed {
				respondTenantNotFound(w, r)
				return
			}
			ctx := withTenantScope(r.Context(), scope, tenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func respondTenantNotFound(w http.ResponseWriter, r *http.Request) {
	RespondError(w, r, apperr.NotFoundMsg("tenant not found"))
}

// PlatformHandler serves platform-only endpoints (e.g. list tenants).
type PlatformHandler struct {
	queries TenantDirectory
}

// NewPlatformHandler returns a handler that uses the given TenantDirectory for DB access.
func NewPlatformHandler(queries TenantDirectory) *PlatformHandler {
	if isNilTenantTarget(queries) {
		queries = nil
	}
	return &PlatformHandler{queries: queries}
}

// tenantListItem is the JSON shape for one tenant in the list response.
type tenantListItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at,omitempty"`
}

// MountLoggingRoutes registers platform logging control endpoints (/level).
// Mount the router at /api/v1/platform/logging (not /api/v1/platform) so tenant
// banner routes (/platform/incidents|maintenance|alerts) are not shadowed.
func MountLoggingRoutes(r chi.Router) {
	r.Get("/level", HandleGetLogLevel)
	r.Put("/level", HandleSetLogLevel)
}

// HandleListTenants returns all tenants (platform admin only).
func (h *PlatformHandler) HandleListTenants(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.queries == nil {
		RespondError(w, r, apperr.Internal("tenant directory unavailable", nil))
		return
	}
	list, err := h.queries.ListTenantSummaries(r.Context())
	if err != nil {
		RespondError(w, r, apperr.Internal("failed to list tenants", err))
		return
	}
	items := make([]tenantListItem, 0, len(list))
	for _, t := range list {
		createdAt := ""
		if t.CreatedAt.Valid {
			createdAt = t.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		var idStr string
		if t.ID.Valid {
			if v, err := t.ID.Value(); err == nil && v != nil {
				idStr = v.(string)
			}
		}
		items = append(items, tenantListItem{ID: idStr, Name: t.Name, CreatedAt: createdAt})
	}
	RespondJSON(w, http.StatusOK, items)
}
