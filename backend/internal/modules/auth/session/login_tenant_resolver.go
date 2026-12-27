package session

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) resolveTenantAndRole(
	ctx context.Context,
	user *types.User,
	tenantWorkspace, expectedTenantID string,
) (*Identity, error) {
	tenantWorkspace = strings.TrimSpace(tenantWorkspace)
	expectedTenantID = tenant.SanitizeID(strings.TrimSpace(expectedTenantID))
	var role string
	var effectiveTenantID string
	var identity *Identity
	var landingCompanyID string

	if tenantWorkspace != "" {
		resolvedTenant, lookupErr := s.resolveWorkspaceTenant(ctx, tenantWorkspace)
		if lookupErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx,
				"auth.login.tenant_lookup_failed",
				"auth.service",
				"resolve_tenant",
				lookupErr,
			)
		}
		effectiveTenantID = tenant.SanitizeID(strings.TrimSpace(resolvedTenant.ID))
		landingCompanyID = s.canonicalLoginCompanyID(ctx, user, effectiveTenantID)
		scopedCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: effectiveTenantID, CompanyID: landingCompanyID})

		r, err := s.userRepo.GetEffectiveRoleForUser(scopedCtx, user.ID)
		if err != nil {
			if isPlatformAdminUser(user) {
				r = strings.TrimSpace(user.RoleType)
			} else {
				return nil, logging.LogInfraErrorAndReturn(
					ctx,
					"auth.login.role_resolution_failed",
					"auth.service",
					"resolve_role",
					err,
				)
			}
		}
		if r == "" {
			// A platform operator holds no workspace role (their row has no
			// tenant): the answer is the operator address, not "another
			// workspace".
			if isPlatformAdminUser(user) || s.holdsPlatformRole(ctx, user) {
				return nil, platformAdminWrongSurfaceError(ctx)
			}
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.workspace_role_denied",
				"auth.service",
				"resolve_role",
				types.ErrWorkspaceAccessDenied,
			)
		}
		role = r
		// Try to get enriched identity from user_roles
		ri, err := s.resolvedRoleIdentity(scopedCtx, user, "auth.login.role_resolution_failed")
		if err != nil {
			return nil, err
		}
		if ri != nil {
			if strings.TrimSpace(ri.RoleType) != "" {
				role = strings.TrimSpace(ri.RoleType)
			}
			identity = &Identity{
				TenantID:     effectiveTenantID,
				CompanyID:    ri.CompanyID,
				Role:         role,
				BaseRoleType: ri.BaseRoleType,
				EmployeeID:   user.EmployeeID,
				RoleID:       ri.RoleID,
				WarehouseIDs: ri.WarehouseIDs,
				Others:       ri.Others,
			}
		}
	} else {
		effectiveTenantID = tenant.SanitizeID(strings.TrimSpace(user.TenantID))
		landingCompanyID = s.canonicalLoginCompanyID(ctx, user, effectiveTenantID)
		roleCtx := ownRoleRowsContext(ctx, user.ID, effectiveTenantID, landingCompanyID)
		r, err := s.userRepo.GetEffectiveRoleForUser(roleCtx, user.ID)
		if err != nil {
			if isPlatformAdminUser(user) {
				r = strings.TrimSpace(user.RoleType)
			} else {
				return nil, logging.LogInfraErrorAndReturn(ctx, "auth.login.role_resolution_failed", "auth.service", "resolve_role", err)
			}
		}
		if r == "" && (isPlatformAdminUser(user) || strings.EqualFold(strings.TrimSpace(user.RoleType), "setup_admin")) {
			r = user.RoleType
		}

		if effectiveTenantID == "" && r != "platform_admin" {
			resolved, resolveErr := s.userRepo.ResolveTenantForUser(ownRoleRowsContext(ctx, user.ID, "", ""), user.ID)
			if resolveErr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "auth.login.tenant_resolve_failed", slog.String("user_id", user.ID), logging.ErrorAttr(resolveErr))
			} else if resolved != "" {
				effectiveTenantID = tenant.SanitizeID(strings.TrimSpace(resolved))
				logging.InfraEvent(ctx, slog.LevelInfo, "auth.login.tenant_resolved_from_roles", slog.String("user_id", user.ID), slog.String("tenant_id", effectiveTenantID))
			}
			if effectiveTenantID == "" && !strings.EqualFold(r, "setup_admin") {
				return nil, logging.LogDomainErrorAndReturn(ctx, "auth.login.tenant_resolution_failed", "auth.service", "resolve_tenant", apperr.Validation("user has no tenant assignment; contact your administrator"))
			}
			if effectiveTenantID != "" {
				landingCompanyID = s.canonicalLoginCompanyID(ctx, user, effectiveTenantID)
				roleCtx = tenant.WithScope(ctx, tenant.Scope{TenantID: effectiveTenantID, CompanyID: landingCompanyID})
				if scopedRole, scopedErr := s.userRepo.GetEffectiveRoleForUser(roleCtx, user.ID); scopedErr != nil {
					return nil, logging.LogInfraErrorAndReturn(
						ctx, "auth.login.role_resolution_failed", "auth.service", "resolve_role", scopedErr,
					)
				} else if scopedRole != "" {
					r = scopedRole
				}
			}
		}
		role = r

		// Try enriched identity
		scopedCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: effectiveTenantID, CompanyID: landingCompanyID})
		ri, err := s.resolvedRoleIdentity(scopedCtx, user, "auth.login.role_resolution_failed")
		if err != nil {
			return nil, err
		}
		if ri != nil {
			if strings.TrimSpace(ri.RoleType) != "" {
				role = strings.TrimSpace(ri.RoleType)
			}
			identity = &Identity{
				TenantID:     effectiveTenantID,
				CompanyID:    ri.CompanyID,
				Role:         role,
				BaseRoleType: ri.BaseRoleType,
				EmployeeID:   user.EmployeeID,
				RoleID:       ri.RoleID,
				WarehouseIDs: ri.WarehouseIDs,
				Others:       ri.Others,
			}
		}
	}

	if err := s.enforceIsolationGuard(ctx, role, user.RoleType, effectiveTenantID, expectedTenantID); err != nil {
		return nil, err
	}

	if role == "" {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.role_resolution_empty",
			"auth.service",
			"resolve_role",
			types.ErrWorkspaceAccessDenied,
		)
	}

	// Fallback: if enriched identity resolution failed, build minimal identity
	if identity == nil {
		identity = &Identity{
			TenantID:   effectiveTenantID,
			Role:       role,
			EmployeeID: user.EmployeeID,
		}
	}
	applyLoginCompanyFallback(identity, landingCompanyID)

	scopedCtxFetch := tenant.WithScope(ctx, tenant.Scope{TenantID: effectiveTenantID})
	companies, err := s.userRepo.GetUserCompaniesForJWT(scopedCtxFetch, user.ID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.login.fetch_companies_failed", slog.String("user_id", user.ID), logging.ErrorAttr(err))
	} else if identity != nil {
		identity.Companies = companies
	}

	user.RoleType = role
	return identity, nil
}

// holdsPlatformRole reports whether the account's own role rows (read across
// tenants) make it a platform operator.
func (s *Service) holdsPlatformRole(ctx context.Context, user *types.User) bool {
	role, err := s.userRepo.GetEffectiveRoleForUser(ownRoleRowsContext(ctx, user.ID, "", ""), user.ID)
	return err == nil && tenant.IsPlatformAdminRole(role)
}
