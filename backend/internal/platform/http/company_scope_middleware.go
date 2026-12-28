package http

import (
	"context"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"time"

	platformcache "github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyAccessKey struct {
	userID    string
	tenantID  string
	companyID string
}

const (
	// Keep this shorter than other middleware caches to reduce stale authz windows.
	accessCacheTTL = 30 * time.Second
	// Upper bound avoids unbounded memory growth under high tenant/user churn.
	accessCacheMaxEntries = 50_000
)

var companyAccessDecisionCache = platformcache.NewLocalTTLCache[companyAccessKey, bool](
	accessCacheTTL,
	accessCacheMaxEntries,
)

// companyScopeWhitelistedPaths are endpoints that operate at user, tenant, or platform level
// and do not need to be strictly scoped to the X-Company-ID header.
var companyScopeWhitelistedPaths = map[string]bool{
	"/auth/me": true, "/auth/refresh": true, "/auth/logout": true, "/auth/change-password": true,
	"/auth/handoff": true,
	// switch-company checks membership and the role in the target company itself;
	// the client may already send the target company while its token is the old one.
	"/auth/switch-company":        true,
	"/functions/getUserCompanies": true,
	// trackSession resolves company from JWT via ResolveScope; header X-Company-ID can
	// lag UI selection shortly after login and falsely trigger company_access_denied.
	"/functions/trackSession": true,
	"/entities/Tenant":        true,
	"/entities/Company":       true,
	"/entities/Module":        true,
	"/entities/TenantModule":  true,
	"/entities/UserSession":   true,
	// Client-side AuditLogger emits events before X-Company-ID is pinned (e.g. shortly after login).
	// List/create only — record routes require company scope (no prefix bypass).
	"/entities/AuditLog": true,
}

// errNoAccessToRequestedCompany: the workspace company (token or X-Company-ID)
// is not one the user may act in, so the client must re-scope.
var errNoAccessToRequestedCompany = tenant.CompanyScopeMismatchError("company scope mismatch: no access to the requested company")

// errCompanyHeaderMismatch: X-Company-ID names another company than the token.
var errCompanyHeaderMismatch = tenant.CompanyScopeMismatchError("company scope mismatch: X-Company-ID differs from the session company")

// CompanyAccessQueries verifies whether a user holds an active role in a company.
type CompanyAccessQueries interface {
	CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

func isNilCompanyAccessQueries(q CompanyAccessQueries) bool {
	if q == nil {
		return true
	}
	rv := reflect.ValueOf(q)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// ValidateCompanyScope ensures that when X-Company-ID is set, the company belongs to
// the current tenant AND the user has access to that company.
// Platform admins and platform_admin role bypass this check.
func ValidateCompanyScope(queries CompanyAccessQueries) func(http.Handler) http.Handler {
	if isNilCompanyAccessQueries(queries) {
		queries = nil
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if needsBodyCompanyCheck(scope) {
				r = r.WithContext(tenant.WithCompanyAccessChecker(r.Context(), bodyCompanyAccessChecker(queries, scope)))
			}
			ctx := logging.WithOperation(r.Context(), "authz", "company_scope.validate")

			// Normalized path check matching RequireTenantContext.
			path := strings.TrimSuffix(r.URL.Path, "/")
			pathNorm := path
			if strings.HasPrefix(path, "/api/v1") {
				pathNorm = "/" + strings.TrimPrefix(strings.TrimPrefix(path, "/api/v1"), "/")
			}

			// 1. Cross-tenant platform admins bypass (empty TenantID in JWT with platform admin role).
			if scope.IsPlatformSuperUser() {
				logging.InfraEvent(
					ctx, slog.LevelInfo, "authz.company_scope.bypass",
					slog.String("reason", "platform_super_user"),
					slog.String("user_id", scope.UserID),
					slog.String("path", pathNorm),
				)
				next.ServeHTTP(w, r)
				return
			}

			// 2. Impersonation sessions created by elevated platform roles may bypass company checks.
			// Require explicit impersonation metadata so tenant-bound roles cannot silently bypass.
			if scope.ImpersonatorID != "" && tenant.IsPlatformAdminRole(scope.ImpersonatorRole) {
				logging.InfraEvent(
					ctx, slog.LevelInfo, "authz.company_scope.bypass",
					slog.String("reason", "platform_admin_impersonation"),
					slog.String("user_id", scope.UserID),
					slog.String("tenant_id", scope.TenantID),
					slog.String("impersonator_id", scope.ImpersonatorID),
					slog.String("path", pathNorm),
				)
				next.ServeHTTP(w, r)
				return
			}

			// Whitelisted routes work at user, tenant or platform level and skip
			// the company checks below, except that a company the caller named
			// in X-Company-ID (its token carries none) must still be one it may
			// act in: AuditLog and the session routes would otherwise read and
			// write another company's rows.
			if isCompanyScopeWhitelisted(path, pathNorm) {
				if companyCameFromHeader(r.Context()) && scope.TenantID != "" && scope.UserID != "" {
					if !companyAccessAllowed(w, r, queries, scope) {
						return
					}
				}
				next.ServeHTTP(w, r)
				return
			}

			// 3. The token's company is authoritative; a different X-Company-ID is
			// scope drift (another tab switched company, a stale header) and must not
			// silently run in the token's company.
			if hasCompanyHeaderMismatch(r.Context()) {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "authz.company_scope.denied",
					slog.String("reason", "header_token_company_mismatch"),
					slog.String("user_id", scope.UserID),
					slog.String("company_id", scope.CompanyID),
					slog.String("path", pathNorm),
				)
				RespondError(w, r, errCompanyHeaderMismatch)
				return
			}

			companyRequired := routeRequiresCompanyScope(pathNorm)
			normalizedCompanyID := normalizeCompanyID(scope.CompanyID)
			if companyRequired && normalizedCompanyID == "" {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "authz.company_scope.denied",
					slog.String("reason", "missing_company_scope"),
					slog.String("user_id", scope.UserID),
					slog.String("tenant_id", scope.TenantID),
					slog.String("path", pathNorm),
				)
				RespondError(w, r, tenant.MissingCompanyScopeError("request"))
				return
			}
			if normalizedCompanyID == "" || scope.TenantID == "" {
				next.ServeHTTP(w, r)
				return
			}

			if keyScope, verified := r.Context().Value(verifiedAPIKeyScopeContextKey{}).(companyAccessKey); verified {
				if keyScope.userID != scope.UserID || keyScope.tenantID != scope.TenantID || normalizeCompanyID(keyScope.companyID) != normalizedCompanyID {
					RespondError(w, r, tenant.CompanyScopeMismatchError("company scope mismatch: API key is bound to a different company"))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			// 4. Check local cache (PERF-001)
			key := companyAccessKey{userID: scope.UserID, tenantID: scope.TenantID, companyID: normalizedCompanyID}
			now := time.Now()
			if allowed, ok := companyAccessDecisionCache.Get(now, key); ok {
				if allowed {
					next.ServeHTTP(w, r)
				} else {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "authz.company_scope.denied",
						slog.String("reason", "cache_denied"),
						slog.String("company_id", normalizedCompanyID),
					)
					RespondError(w, r, errNoAccessToRequestedCompany)
				}
				return
			}

			// 5. SEC-001: Verify user actually has access to this company
			allowed, err := queries.CheckUserCompanyAccess(
				r.Context(),
				scope.UserID,
				normalizedCompanyID,
				scope.TenantID,
			)
			if err != nil {
				RespondError(w, r, apperr.Internal("failed to verify company access", err))
				return
			}

			companyAccessDecisionCache.Set(now, key, allowed)

			if !allowed {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "authz.company_scope.denied",
					slog.String("reason", "db_denied"),
					slog.String("company_id", normalizedCompanyID),
				)
				RespondError(w, r, errNoAccessToRequestedCompany)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// needsBodyCompanyCheck reports whether a request-body company_id must be
// membership-checked before ResolveScope adopts it: ordinary tenant users
// whose token and headers carry no company.
func needsBodyCompanyCheck(scope tenant.Scope) bool {
	if strings.TrimSpace(scope.UserID) == "" || strings.TrimSpace(scope.TenantID) == "" {
		return false
	}
	if strings.TrimSpace(scope.CompanyID) != "" || scope.IsPlatformSuperUser() || scope.IsSuperAdmin() || scope.IsSetupAdmin() {
		return false
	}
	return !(scope.ImpersonatorID != "" && tenant.IsPlatformAdminRole(scope.ImpersonatorRole))
}

// bodyCompanyAccessChecker applies the X-Company-ID membership rule (company in
// the tenant and a role in it, or a tenant-wide admin role) to body company ids.
func bodyCompanyAccessChecker(queries CompanyAccessQueries, scope tenant.Scope) tenant.CompanyAccessChecker {
	return func(ctx context.Context, companyID string) (bool, error) {
		companyID = normalizeCompanyID(companyID)
		if companyID == "" || queries == nil {
			return true, nil
		}
		key := companyAccessKey{userID: scope.UserID, tenantID: scope.TenantID, companyID: companyID}
		now := time.Now()
		if allowed, ok := companyAccessDecisionCache.Get(now, key); ok {
			return allowed, nil
		}
		allowed, err := queries.CheckUserCompanyAccess(ctx, scope.UserID, companyID, scope.TenantID)
		if err != nil {
			return false, apperr.Internal("failed to verify company access", err)
		}
		companyAccessDecisionCache.Set(now, key, allowed)
		return allowed, nil
	}
}

func normalizeCompanyID(companyID string) string {
	return tenant.SanitizeID(strings.TrimSpace(companyID))
}

// isCompanyScopeWhitelisted returns true if the path is not specific to a single company.
func isCompanyScopeWhitelisted(path, pathNorm string) bool {
	if companyScopeWhitelistedPaths[path] || companyScopeWhitelistedPaths[pathNorm] {
		return true
	}

	for k := range companyScopeWhitelistedPaths {
		// Entity collection routes are whitelisted by exact path only so
		// /entities/UserRole/{id} and similar record routes stay company-scoped.
		if strings.HasPrefix(k, "/entities/") {
			continue
		}
		if strings.HasPrefix(path, k+"/") || strings.HasPrefix(pathNorm, k+"/") {
			return true
		}
	}
	return false
}

func routeRequiresCompanyScope(pathNorm string) bool {
	entity := entityFromPath(pathNorm)
	if entity == "" {
		return false
	}
	return !tenant.IsEntityWithoutCompanyScope(entitypolicy.NormalizeEntity(entity))
}

func entityFromPath(pathNorm string) string {
	parts := strings.Split(strings.Trim(pathNorm, "/"), "/")
	for idx := 0; idx < len(parts)-1; idx++ {
		if parts[idx] != "entities" {
			continue
		}
		return parts[idx+1]
	}
	return ""
}

// StopCompanyAccessCache stops the background pruner goroutine for the
// company access decision cache. Call this during application shutdown.
func StopCompanyAccessCache() {
	companyAccessDecisionCache.Close()
}

// clearCompanyAccessCache drops every cached company-access decision; it runs
// whenever role assignments change (see StartRBACCacheInvalidationSubscriber).
func clearCompanyAccessCache() {
	companyAccessDecisionCache.RemoveWhere(func(companyAccessKey) bool { return true })
}

// companyAccessAllowed checks that the caller holds a role in the request's
// company (cached), answering 403 company_scope_mismatch when it does not.
func companyAccessAllowed(w http.ResponseWriter, r *http.Request, queries CompanyAccessQueries, scope tenant.Scope) bool {
	companyID := normalizeCompanyID(scope.CompanyID)
	key := companyAccessKey{userID: scope.UserID, tenantID: scope.TenantID, companyID: companyID}
	now := time.Now()
	allowed, ok := companyAccessDecisionCache.Get(now, key)
	if !ok {
		if queries == nil {
			RespondError(w, r, errNoAccessToRequestedCompany)
			return false
		}
		var err error
		allowed, err = queries.CheckUserCompanyAccess(r.Context(), scope.UserID, companyID, scope.TenantID)
		if err != nil {
			RespondError(w, r, apperr.Internal("failed to verify company access", err))
			return false
		}
		companyAccessDecisionCache.Set(now, key, allowed)
	}
	if !allowed {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "authz.company_scope.denied",
			slog.String("reason", "header_company_not_member"),
			slog.String("company_id", companyID),
		)
		RespondError(w, r, errNoAccessToRequestedCompany)
		return false
	}
	return true
}
