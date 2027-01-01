package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxImpersonationTokenAge bounds ad-hoc platform-admin impersonation (DEF-015).
// A platform-admin/setup_admin token may scope into a tenant (host-derived or
// X-Tenant-ID) only while the token is younger than this window. Once the token
// age exceeds it, impersonation is rejected fail-closed and the operator must
// re-authenticate to continue acting inside a tenant. This is the interim
// time-bound until an explicit start/stop impersonation grant lifecycle exists.
const maxImpersonationTokenAge = time.Hour

// companyHeaderMismatchContextKey marks a request whose X-Company-ID differs
// from the token's company.
type companyHeaderMismatchContextKey struct{}

// companyFromHeaderContextKey marks a request whose company came from
// X-Company-ID because the token carries none: it is the caller's claim, not
// the server's, until a membership check confirms it.
type companyFromHeaderContextKey struct{}

func companyCameFromHeader(ctx context.Context) bool {
	v, _ := ctx.Value(companyFromHeaderContextKey{}).(bool)
	return v
}

func hasCompanyHeaderMismatch(ctx context.Context) bool {
	v, _ := ctx.Value(companyHeaderMismatchContextKey{}).(bool)
	return v
}

// impersonationTokenExpired reports whether the claims' token is older than the
// max impersonation window. Missing IssuedAt fails closed for impersonation
// sessions so unbounded operator access cannot occur.
func impersonationTokenExpired(claims *platformauth.Claims, now time.Time) bool {
	if claims == nil {
		return true
	}
	if claims.IssuedAt == nil {
		return true
	}
	return now.Sub(claims.IssuedAt.Time) > maxImpersonationTokenAge
}

// impersonationTokenAgeSeconds returns the token's age in seconds for audit
// observability. Returns -1 when the issue time is unknown.
func impersonationTokenAgeSeconds(claims *platformauth.Claims, now time.Time) int64 {
	if claims == nil || claims.IssuedAt == nil {
		return -1
	}
	return int64(now.Sub(claims.IssuedAt.Time).Seconds())
}

// TenantScopeMiddleware extracts tenant scope from authenticated claims and
// an optional X-Company-ID header, then stores it in the request context.
// Must be placed AFTER AuthMiddleware in the middleware chain.
//
// auditWriter is optional: when non-nil, platform admin impersonation events
// are durably written to audit_logs in addition to the structured log.
func TenantScopeMiddleware(auditWriter *ImpersonationAuditWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := UserFromContext(r.Context())
			scope := tenant.FromContext(r.Context())
			hostTenantID := tenant.SanitizeID(strings.TrimSpace(scope.TenantID))

			var claimsTenantID string
			if claims != nil {
				claimsTenantID = tenant.SanitizeID(strings.TrimSpace(claims.TenantID))
			}

			if claims != nil {
				if claimsTenantID != "" {
					if hostTenantID != "" && hostTenantID != claimsTenantID &&
						!isTenantMismatchAllowedRole(claims.Role) {
						logging.InfraEvent(
							r.Context(), slog.LevelWarn, "http.tenant_scope.mismatch",
							slog.String("host_tenant_id", hostTenantID),
							slog.String("claims_tenant_id", claimsTenantID),
							slog.String("user_id", claims.UserID),
							slog.String("role", claims.Role),
						)
						RespondError(w, r, apperr.Forbidden("tenant context mismatch"))
						return
					}
					scope.TenantID = claimsTenantID
				} else {
					// DEF-005: Tenant isolation guard bypass via X-Tenant-ID spoofing
					if hostTenantID != "" && !isTenantMismatchAllowedRole(claims.Role) {
						logging.InfraEvent(
							r.Context(), slog.LevelWarn, "http.tenant_scope.spoof_attempt",
							slog.String("host_tenant_id", hostTenantID),
							slog.String("user_id", claims.UserID),
							slog.String("role", claims.Role),
						)
						RespondError(w, r, apperr.Forbidden("unauthorized tenant context access"))
						return
					}
				}

				// Impersonation detection: if a platform admin is acting in a specific tenant context
				// (from host or X-Tenant-ID), track them as an impersonator.
				if isTenantMismatchAllowedRole(claims.Role) && hostTenantID != "" && hostTenantID != claimsTenantID {
					scope.TenantID = hostTenantID
					scope.ImpersonatorID = claims.UserID
					scope.ImpersonatorRole = tenant.NormalizeRoleForScope(
						claims.Role,
						claimsTenantID,
					)
				}

				// Loopback / path-based tenant UX
				if isTenantMismatchAllowedRole(claims.Role) && claimsTenantID == "" &&
					strings.TrimSpace(scope.TenantID) == "" {
					if tid := tenant.SanitizeID(strings.TrimSpace(r.Header.Get("X-Tenant-ID"))); tid != "" {
						scope.TenantID = tid
						scope.ImpersonatorID = claims.UserID
						scope.ImpersonatorRole = tenant.NormalizeRoleForScope(
							claims.Role,
							claimsTenantID,
						)
					}
				}

				// A self-signup setup_admin is not a platform operator: it may only
				// act inside the workspace it created (tenants.created_by_id).
				if isSetupAdminRole(claims.Role) && scope.TenantID != "" && scope.TenantID != claimsTenantID {
					if !setupAdminMayClaimTenant(r.Context(), scope.TenantID, claims.UserID) {
						logging.InfraEvent(
							r.Context(), slog.LevelWarn, "http.tenant_scope.setup_admin_tenant_denied",
							slog.String("tenant_id", scope.TenantID),
							slog.String("user_id", claims.UserID),
						)
						RespondError(w, r, apperr.Forbidden("unauthorized tenant context access"))
						return
					}
				}

				// DEF-015: Bound ad-hoc impersonation by token age. Impersonation is
				// inferred per-request and has no explicit start/stop grant, so a
				// platform-admin token could otherwise scope into a tenant for the
				// whole token/refresh lifetime. Reject (fail closed) once the token
				// is older than the max impersonation window and emit a clear stop
				// audit event so the bounded session is observable.
				if scope.ImpersonatorID != "" && impersonationTokenExpired(claims, time.Now()) {
					logging.DomainEvent(
						r.Context(), "platform.admin.impersonation_rejected",
						slog.String("reason", "token_age_exceeded"),
						slog.String("target_tenant_id", scope.TenantID),
						slog.String("admin_id", scope.ImpersonatorID),
						slog.String("admin_role", scope.ImpersonatorRole),
						slog.String("request_path", r.URL.Path),
						slog.String("request_method", r.Method),
						slog.Bool("is_impersonated", false),
					)
					RespondError(w, r, apperr.Forbidden("impersonation session expired; re-authenticate to continue"))
					return
				}

				scope.UserID = claims.UserID
				scope.Role = tenant.NormalizeRoleForScope(claims.Role, claimsTenantID)

				// Enriched JWT fields (Phase 0): populate scope from signed token.
				scope.BaseRoleType = claims.BaseRoleType
				scope.EmployeeID = claims.EmployeeID
				scope.CustomerID = strings.TrimSpace(claims.CustomerID)
				scope.TillRegisterID = strings.TrimSpace(claims.RegisterID)
				scope.RoleID = claims.RoleID
				scope.Held = tenant.Held(claims.WarehouseIDs, claims.OtherRoles)
				scope = scope.Behind(claims.Person)
				scope.DelegatedPlatformOperator = claims.DelegatedPlatformOperator
				scope.PlatformOwner = claims.PlatformOwner

				// CompanyID from enriched token is trusted (signed by server).
				if claims.CompanyID != "" {
					scope.CompanyID = tenant.SanitizeID(strings.TrimSpace(claims.CompanyID))
				}
			}

			// X-Company-ID selects the company only when the token carries none. A
			// token company is authoritative (the token's role belongs to it); a
			// different header is marked here and rejected by ValidateCompanyScope
			// with company_scope_mismatch so the client re-scopes via switch-company.
			headerCompanyMismatch := false
			companyFromHeader := false
			if companyID := tenant.SanitizeID(strings.TrimSpace(r.Header.Get("X-Company-ID"))); companyID != "" {
				if scope.CompanyID == "" {
					// A company is always some tenant's company. With no tenant
					// in scope (an anonymous call on the main host, a signup
					// owner before onboarding) there is nothing to check the
					// header against, so it names no company.
					if strings.TrimSpace(scope.TenantID) != "" {
						scope.CompanyID = companyID
						companyFromHeader = true
					}
				} else if companyID != scope.CompanyID {
					headerCompanyMismatch = true
				}
			}

			ctx := tenant.WithScope(r.Context(), scope)
			if headerCompanyMismatch {
				ctx = context.WithValue(ctx, companyHeaderMismatchContextKey{}, true)
			}
			if companyFromHeader {
				ctx = context.WithValue(ctx, companyFromHeaderContextKey{}, true)
			}

			if scope.ImpersonatorID != "" {
				recordImpersonation(ctx, r, scope, claims, auditWriter)
			}

			if scope.CompanyID != "" {
				ctx = logging.WithCompanyID(ctx, scope.CompanyID)
			}
			logging.SetRequestLogIdentity(ctx, scope.TenantID, scope.CompanyID, scope.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// recordImpersonation logs a platform admin acting inside a tenant and writes
// it durably to audit_logs (GAP-019) when an audit writer is wired.
func recordImpersonation(ctx context.Context, r *http.Request, scope tenant.Scope, claims *platformauth.Claims, auditWriter *ImpersonationAuditWriter) {
	logging.DomainEvent(
		ctx, "platform.admin.impersonation_started",
		slog.String("target_tenant_id", scope.TenantID),
		slog.String("admin_id", scope.ImpersonatorID),
		slog.String("admin_role", scope.ImpersonatorRole),
		slog.String("request_path", r.URL.Path),
		slog.String("request_method", r.Method),
		slog.Bool("is_impersonated", true),
		slog.Int64("token_age_seconds", impersonationTokenAgeSeconds(claims, time.Now())),
	)
	if auditWriter != nil {
		auditWriter.WriteAsync(ctx, scope.ImpersonatorID, scope.ImpersonatorRole, scope.TenantID, r.URL.Path, r.Method)
	}
}

func isSetupAdminRole(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "setup_admin")
}

// SetupAdminTenantClaimCheck reports whether a tenant-less setup_admin user may
// act inside tenantID (true only for the workspace that user created).
type SetupAdminTenantClaimCheck func(ctx context.Context, tenantID, userID string) (bool, error)

var setupAdminTenantClaim atomic.Pointer[SetupAdminTenantClaimCheck]

// SetSetupAdminTenantClaimCheck installs the membership check used by
// TenantScopeMiddleware. Without one, setup_admin tenant adoption is denied.
func SetSetupAdminTenantClaimCheck(fn SetupAdminTenantClaimCheck) {
	if fn == nil {
		setupAdminTenantClaim.Store(nil)
		return
	}
	setupAdminTenantClaim.Store(&fn)
}

func setupAdminMayClaimTenant(ctx context.Context, tenantID, userID string) bool {
	fn := setupAdminTenantClaim.Load()
	if fn == nil || strings.TrimSpace(userID) == "" {
		return false
	}
	ok, err := (*fn)(ctx, tenantID, userID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "http.tenant_scope.setup_admin_check_failed",
			logging.ErrorAttr(err), slog.String("tenant_id", tenantID))
		return false
	}
	return ok
}

func isTenantMismatchAllowedRole(role string) bool {
	// Keep aligned with tenant.IsPlatformAdminRole (JWT aliases before normalization) plus setup_admin.
	return tenant.IsPlatformAdminRole(role) || strings.EqualFold(strings.TrimSpace(role), "setup_admin")
}
