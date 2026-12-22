package authcore

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// claimsContextKey is the type for the context key storing JWT claims.
type claimsContextKey string

// ClaimsContextKey is the context key for JWT claims. Used by auth middleware
// and permission checks. Must be the same key in both places.
var ClaimsContextKey = claimsContextKey("auth_claims")

// CheckPermission returns nil when the caller has the required permission and
// an error otherwise. It resolves the role from the request context (JWT
// claims first, tenant scope second) so callers don't need to repeat that
// logic in every handler.
//
// For custom roles (identified by a role_id in context), it delegates to the
// CustomRoleLoader to check the role_permissions table, falling back to the
// base role's static permissions.
func CheckPermission(ctx context.Context, resource string, action Action) error {
	subject := permissionSubjectFromContext(ctx)
	if subject.role == "" {
		return apperr.Unauthorized("unauthenticated: no role in context")
	}

	if err := enforceCompanyScope(ctx, subject.role); err != nil {
		if apperr.IsForbidden(err) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, subject.role, err.Error())
		}
		return err
	}

	_, err := ResolvePermission(ctx, subject, resource, action)
	if err != nil {
		if apperr.IsForbidden(err) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, subject.role, err.Error())
		}
		return err
	}
	return nil
}

// HasPermissionCtx is a boolean convenience wrapper around CheckPermission.
func HasPermissionCtx(ctx context.Context, resource string, action Action) bool {
	return CheckPermission(ctx, resource, action) == nil
}

// CheckPermissionForRole checks whether a specific role (not the caller's)
// has the required permission. Unlike CheckPermission, this does NOT extract
// the role from the context — it uses the explicitly provided role and roleID.
func CheckPermissionForRole(ctx context.Context, role, roleID, baseRoleType, resource string, action Action) bool {
	if baseRoleType == "" {
		baseRoleType = role
	}
	subject := permissionSubject{
		role:         role,
		roleID:       roleID,
		baseRoleType: baseRoleType,
	}
	res, err := ResolvePermission(ctx, subject, resource, action)
	return err == nil && res.Allowed
}

// VerifyAccess merges request-provided tenant/company IDs with the context scope
// and checks if the resulting role has the required permission.
// Includes per-company hard rejection for company-scoped roles.
func VerifyAccess(
	ctx context.Context,
	resource string,
	action Action,
	tenantID, companyID string,
) (tenant.ResolvedScope, error) {
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return resolved, err
	}

	if err := enforceCompanyScope(ctx, resolved.Role); err != nil {
		if apperr.IsForbidden(err) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, resolved.Role, err.Error())
		}
		return resolved, err
	}

	subject := permissionSubject{
		role:         resolved.Role,
		roleID:       resolved.RoleID,
		baseRoleType: resolved.BaseRoleType,
		warehouseIDs: resolved.MainGrant().WarehouseIDs,
		others:       resolved.OtherGrants(),
		companyID:    resolved.CompanyID,
	}
	if subject.baseRoleType == "" {
		subject.baseRoleType = resolved.Role
	}

	_, permErr := ResolvePermission(ctx, subject, resource, action)
	if permErr != nil {
		if apperr.IsForbidden(permErr) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, resolved.Role, permErr.Error())
		}
		return resolved, apperr.Forbidden("insufficient permissions for " + resource)
	}
	return resolved, nil
}

// CheckPermissionWithLimits performs both RBAC permission check and role-limit
// enforcement. Returns (RoleLimits, nil) on success, or an error if the caller
// lacks the required permission.
func CheckPermissionWithLimits(ctx context.Context, resource string, action Action) (RoleLimits, error) {
	subject := permissionSubjectFromContext(ctx)
	if subject.role == "" {
		return RoleLimits{}, apperr.Unauthorized("unauthenticated: no role in context")
	}

	if err := enforceCompanyScope(ctx, subject.role); err != nil {
		if apperr.IsForbidden(err) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, subject.role, err.Error())
		}
		return RoleLimits{}, err
	}

	res, err := ResolvePermission(ctx, subject, resource, action)
	if err != nil {
		if apperr.IsForbidden(err) && !plugincaps.IsSilentPermissionCheck(ctx) {
			auditPermissionDenied(ctx, resource, action, subject.role, err.Error())
		}
		return RoleLimits{}, err
	}
	return res.Limits, nil
}

// roleFromContext extracts the caller's role from JWT claims (injected by auth
// middleware) or from the tenant scope context value.
func roleFromContext(ctx context.Context) string {
	// Try JWT claims stored by platform/http.AuthMiddleware.
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil && claims.Role != "" {
		return claims.Role
	}
	// Fall back to tenant scope (set by tenant middleware).
	if scope := tenant.FromContext(ctx); scope.Role != "" {
		return scope.Role
	}
	return ""
}

// baseRoleFromContext extracts BaseRoleType from enriched JWT claims.
func baseRoleFromContext(ctx context.Context) string {
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil && claims.BaseRoleType != "" {
		return claims.BaseRoleType
	}
	if scope := tenant.FromContext(ctx); scope.BaseRoleType != "" {
		return scope.BaseRoleType
	}
	return ""
}

// roleIDFromContext extracts the custom RoleID from enriched JWT claims.
// Returns "" for system roles (which have no role_id in the token).
func roleIDFromContext(ctx context.Context) string {
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil && claims.RoleID != "" {
		return claims.RoleID
	}
	if scope := tenant.FromContext(ctx); scope.RoleID != "" {
		return scope.RoleID
	}
	return ""
}

func apiKeyScopesFromContext(ctx context.Context) []string {
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil && len(claims.APIScopes) > 0 {
		return claims.APIScopes
	}
	return nil
}

// enforceCompanyScope performs per-company hard rejection.
// If the user's JWT binds them to a specific company (company_id in claims),
// and the request scope targets a DIFFERENT company, the operation is rejected.
//
// Exempt:
// - Platform admins / tenant admins (no company_id in their JWT = tenant-wide access)
// - Requests with no company scope at all (tenant-level operations)
func enforceCompanyScope(ctx context.Context, role string) error {
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil {
		switch strings.ToLower(strings.TrimSpace(claims.Role)) {
		case "pos_cashier", "pos_supervisor", "pos_admin":
			if strings.TrimSpace(claims.CompanyID) == "" {
				return apperr.Forbidden("POS session is missing its company; sign in again")
			}
		}
	}
	// Roles with tenant-wide or platform-wide access don't have a company_id
	// in their JWT — they can access any company.
	if IsTenantWideRole(role) {
		return nil
	}

	// Extract the company from the signed JWT claims.
	jwtCompanyID := ""
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil {
		jwtCompanyID = claims.CompanyID
	}
	// No company in JWT = tenant-level role assignment, no company restriction.
	if jwtCompanyID == "" {
		return nil
	}

	// Request scope company: this is what the operation targets.
	scopeCompanyID := ""
	if scope := tenant.FromContext(ctx); scope.CompanyID != "" {
		scopeCompanyID = scope.CompanyID
	}
	// No target company in scope = tenant-level operation, allow.
	if scopeCompanyID == "" {
		return nil
	}

	// HARD REJECT: JWT company ≠ request company.
	if jwtCompanyID != scopeCompanyID {
		return apperr.Forbidden(
			"access denied: role is scoped to company " + jwtCompanyID + ", cannot operate on company " + scopeCompanyID,
		)
	}

	return nil
}
