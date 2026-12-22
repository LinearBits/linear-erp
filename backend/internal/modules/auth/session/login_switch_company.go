package session

import (
	"context"
	"log/slog"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SwitchCompany issues new tokens scoped to the requested company.
func (s *Service) SwitchCompany(ctx context.Context, companyID string) (*authtypes.LoginResult, error) {
	ctx = logging.WithOperation(ctx, "auth", "SwitchCompany")
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" {
		return nil, apperr.Unauthorized("switch company requires authentication")
	}
	companyID = strings.TrimSpace(companyID)
	if companyID == "" {
		return nil, apperr.Validation("company_id is required")
	}

	// Resolve the caller's own principal cross-tenant: scope.UserID is the
	// JWT-verified caller, and users is FORCE RLS, so a tenant-scoped lookup
	// hides the row of any caller whose user record is not in scope.TenantID —
	// e.g. a platform operator who scoped into a tenant to impersonate it. That
	// surfaced as an infra 500 ("user not found") loop instead of resolving the
	// principal. FindByIDForAuth is the established self-lookup (refresh/logout
	// use it) and bypasses RLS for exactly this reason.
	user, err := s.userRepo.FindByIDForAuth(ctx, scope.UserID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.switch_company.user_not_found",
			"auth.service",
			"find_user",
			err,
		)
	}
	if err := checkSessionUser(ctx, user, s); err != nil {
		return nil, err
	}

	companyTenantID, err := s.userRepo.GetCompanyTenantID(ctx, companyID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.switch_company.tenant_lookup_failed", "auth.service", "get_company_tenant", err,
		)
	}
	if scope.TenantID == "" || companyTenantID != scope.TenantID {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.switch_company.denied", "no_access",
			slog.String("user_id", user.ID), slog.String("target_company_id", companyID))
		return nil, apperr.Forbidden("user does not have access to the requested company")
	}

	isTenantLevelAccess := false
	currentRole := ""
	if tenant.IsTenantAdminRole(scope.Role) {
		targetScope := scope
		targetScope.CompanyID = companyID
		roleCtx := tenant.WithScope(ctx, targetScope)
		var roleErr error
		currentRole, roleErr = s.userRepo.GetEffectiveRoleForUser(roleCtx, user.ID)
		if roleErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx, "auth.switch_company.role_resolution_failed", "auth.service", "get_effective_role", roleErr,
			)
		}
		isTenantLevelAccess = tenant.IsTenantAdminRole(currentRole)
	}

	hasAccess := isTenantLevelAccess
	if !hasAccess {
		hasAccess, err = s.userRepo.UserHasActiveRoleForCompany(ctx, user.ID, companyID)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx, "auth.switch_company.access_check_failed", "auth.service", "check_access", err,
			)
		}
	}
	if !hasAccess {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.switch_company.denied", "no_access",
			slog.String("user_id", user.ID), slog.String("target_company_id", companyID))
		return nil, apperr.Forbidden("user does not have access to the requested company")
	}
	if isTenantLevelAccess {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "auth.switch_company.tenant_admin_access",
			slog.String("user_id", user.ID),
			slog.String("tenant_id", scope.TenantID),
			slog.String("target_company_id", companyID),
			slog.String("role", scope.Role),
		)
	}

	identity := &Identity{
		TenantID:   scope.TenantID,
		CompanyID:  companyID,
		EmployeeID: user.EmployeeID,
		SessionID:  requestSessionID(ctx),
	}

	if isTenantLevelAccess {
		// An administrator's role needs nothing the further roles add: it
		// allows every action, everywhere.
		identity.Role = currentRole
	} else {
		ri, roleErr := s.userRepo.GetRoleForCompany(ctx, user.ID, companyID)
		if roleErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx,
				"auth.switch_company.role_resolution_failed",
				"auth.service",
				"get_role_for_company",
				roleErr,
			)
		}
		// Fail closed: never carry the caller's previous-company role into a
		// company where they have no concrete role of their own (privilege bleed).
		if ri == nil || ri.RoleType == "" {
			logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.switch_company.denied", "no_role_in_company",
				slog.String("user_id", user.ID), slog.String("target_company_id", companyID))
			return nil, apperr.Forbidden("user has no role in the requested company")
		}
		identity.Role = ri.RoleType
		identity.BaseRoleType = ri.BaseRoleType
		identity.RoleID = ri.RoleID
		identity.WarehouseIDs, identity.Others = ri.WarehouseIDs, ri.Others
	}

	accessToken, refreshToken, err := s.generateTokens(ctx, user, identity)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.switch_company.token_generation_failed",
			"auth.service",
			"generate_tokens",
			err,
		)
	}

	s.persistCurrentSessionRole(ctx, user, identity)

	logging.DomainEvent(
		ctx, "auth.switch_company.succeeded",
		slog.String("user_id", user.ID),
		slog.String("new_company_id", companyID),
	)

	return s.buildLoginResult(ctx, user, accessToken, refreshToken, identity.TenantID, identity), nil
}
