package session

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ownRoleRowsContext is the context an account's own role rows are read in.
// With a tenant it is that tenant's scope. Without one (a self-signup
// setup_admin before onboarding) no tenant policy admits the rows, so the
// lookup reads across tenants; the queries filter on the account's own id.
func ownRoleRowsContext(ctx context.Context, userID, tenantID, companyID string) context.Context {
	if tenantID != "" {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	}
	return tenant.ContextForOwnRoleRowsLookup(ctx, tenant.Scope{UserID: userID})
}

func isPlatformAdminUser(user *types.User) bool {
	return user != nil && strings.EqualFold(strings.TrimSpace(user.RoleType), "platform_admin")
}

func (s *Service) canonicalLoginCompanyID(ctx context.Context, user *types.User, tenantID string) string {
	if user == nil || strings.TrimSpace(tenantID) == "" {
		return ""
	}
	if companyID := s.lastSessionCompanyID(ctx, user, tenantID); companyID != "" {
		return companyID
	}
	ri, err := s.userRepo.GetResolvedRoleIdentity(
		tenant.WithScope(ctx, tenant.Scope{TenantID: strings.TrimSpace(tenantID)}),
		user.ID,
	)
	if err == nil && ri != nil {
		return strings.TrimSpace(ri.CompanyID)
	}
	return ""
}

// lastSessionCompanyID is the company of the user's last session in tenantID
// (every sign-in and company switch stores it), while the company still
// exists and the user still holds a role that applies there. A sign-in then
// opens where the person last worked, on any device.
func (s *Service) lastSessionCompanyID(ctx context.Context, user *types.User, tenantID string) string {
	tenantID = tenant.SanitizeID(strings.TrimSpace(tenantID))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: user.ID})
	prefs, err := s.userRepo.GetUserPreferences(scoped, tenantID, user.ID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.last_session_prefs_lookup_failed",
			slog.String("user_id", user.ID),
			slog.String("tenant_id", tenantID),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if prefs == nil || len(prefs.CurrentSession) == 0 {
		return ""
	}
	var last types.CurrentSession
	if json.Unmarshal(prefs.CurrentSession, &last) != nil || tenant.SanitizeID(last.TenantID) != tenantID {
		return ""
	}
	companyID := tenant.SanitizeID(strings.TrimSpace(last.CompanyID))
	if companyID == "" {
		return ""
	}
	owner, err := s.userRepo.GetCompanyTenantID(scoped, companyID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.last_session_company_lookup_failed",
			slog.String("user_id", user.ID),
			slog.String("company_id", companyID),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if tenant.SanitizeID(owner) != tenantID {
		return ""
	}
	return s.sessionCompanyID(ctx, user, tenantID, companyID)
}

// sessionCompanyID returns companyID when the user still holds a role that
// applies in it (a company role there or a tenant-wide one), else "".
func (s *Service) sessionCompanyID(ctx context.Context, user *types.User, tenantID, companyID string) string {
	companyID = tenant.SanitizeID(strings.TrimSpace(companyID))
	if user == nil || companyID == "" || strings.TrimSpace(tenantID) == "" {
		return ""
	}
	ri, err := s.userRepo.GetResolvedRoleIdentity(
		tenant.WithScope(ctx, tenant.Scope{TenantID: strings.TrimSpace(tenantID), CompanyID: companyID}),
		user.ID,
	)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.session_company_role_lookup_failed",
			slog.String("user_id", user.ID),
			slog.String("company_id", companyID),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if ri == nil || strings.TrimSpace(ri.CompanyID) != companyID {
		return ""
	}
	return companyID
}

func (s *Service) resolveWorkspaceTenant(ctx context.Context, tenantWorkspace string) (*types.Tenant, error) {
	normalized := NormalizeTenantWorkspaceInput(tenantWorkspace)

	if normalized == "" {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.workspace_invalid",
			"auth.service",
			"workspace_hint",
			types.ErrWorkspaceNotFound,
		)
	}
	firstLabel := normalized
	if i := strings.IndexByte(normalized, '.'); i > 0 {
		firstLabel = normalized[:i]
	}
	if platformhttp.IsReservedTenantHost(firstLabel) {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.login.workspace_reserved",
			slog.String("module", "auth"),
			slog.String("operation", "resolveWorkspaceTenant"),
			slog.String(logging.FieldFailureLocation, "auth.service.resolveWorkspaceTenant"),
			slog.String("failure_step", "validate_tenant_workspace"),
			slog.String("label", firstLabel),
			slog.String("normalized", normalized),
			slog.String("tenant_workspace", tenantWorkspace),
			slog.String("error_kind", string(logging.ErrorKindClient)),
		)
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.workspace_reserved",
			"auth.service",
			"workspace_hint",
			types.ErrWorkspaceNotFound,
		)
	}

	sysLookup, err := pluginkit.ResolveCapability(ctx, s.registry, pluginkit.SystemLookupCapability)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.login.system_repo_unavailable",
			"auth.service",
			"tenant_lookup",
			apperr.Internal("tenant lookup unavailable", err),
		)
	}
	candidates := tenantWorkspaceHostCandidates(normalized, s.appBaseURL)
	resolvedTenantMap, lookupErr := sysLookup.GetTenantByHosts(ctx, candidates)
	if lookupErr != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.login.tenant_lookup_failed",
			"auth.service",
			"tenant_lookup",
			lookupErr,
		)
	}
	tenantID, _ := resolvedTenantMap["id"].(string)
	if resolvedTenantMap == nil || tenantID == "" {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.workspace_unknown_tenant",
			"auth.service",
			"tenant_lookup",
			types.ErrWorkspaceNotFound,
		)
	}
	t := &types.Tenant{}
	t.ID = tenantID
	return t, nil
}

// WorkspaceDisplayName is the name a workspace address shows on its sign-in
// page ("Sign in to Delta Bakery"), or "" when the address names no workspace.
// The address is public already; only the display name is returned.
func (s *Service) WorkspaceDisplayName(ctx context.Context, tenantWorkspace string) string {
	normalized := NormalizeTenantWorkspaceInput(tenantWorkspace)
	if normalized == "" || platformhttp.IsReservedTenantHost(normalized) {
		return ""
	}
	sysLookup, err := pluginkit.ResolveCapability(ctx, s.registry, pluginkit.SystemLookupCapability)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.workspace_display_name.system_repo_unavailable",
			slog.String("workspace", normalized),
			logging.ErrorAttr(err),
		)
		return ""
	}
	row, err := sysLookup.GetTenantByHosts(ctx, tenantWorkspaceHostCandidates(normalized, s.appBaseURL))
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.workspace_display_name.tenant_lookup_failed",
			slog.String("workspace", normalized),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if row == nil {
		return ""
	}
	if active, ok := row["is_active"].(bool); ok && !active {
		return ""
	}
	name, _ := row["name"].(string)
	return strings.TrimSpace(name)
}

func (s *Service) resolveTenantAndRoleForRefresh(
	ctx context.Context,
	user *types.User,
	tokenTenantID, tokenCompanyID, expectedTenantID string,
) (*Identity, error) {
	tokenTenantID = tenant.SanitizeID(strings.TrimSpace(tokenTenantID))
	expectedTenantID = tenant.SanitizeID(strings.TrimSpace(expectedTenantID))

	tenantID := tokenTenantID
	if tenantID == "" {
		tenantID = tenant.SanitizeID(strings.TrimSpace(user.TenantID))
	}
	// A session stays in the company it switched to while the person still
	// has a role there; otherwise it returns to the landing company.
	landingCompanyID := s.sessionCompanyID(ctx, user, tenantID, tokenCompanyID)
	if landingCompanyID == "" {
		landingCompanyID = s.canonicalLoginCompanyID(ctx, user, tenantID)
	}
	roleCtx := ownRoleRowsContext(ctx, user.ID, tenantID, landingCompanyID)
	role, err := s.userRepo.GetEffectiveRoleForUser(roleCtx, user.ID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.refresh.role_resolution_failed",
			"auth.service",
			"resolve_role",
			err,
		)
	}
	if role == "" && (isPlatformAdminUser(user) || strings.EqualFold(strings.TrimSpace(user.RoleType), "setup_admin")) {
		role = user.RoleType
	}

	if tenantID == "" && role != "platform_admin" {
		resolved, resolveErr := s.userRepo.ResolveTenantForUser(ownRoleRowsContext(ctx, user.ID, "", ""), user.ID)
		if resolveErr != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"auth.refresh.tenant_resolve_failed",
				slog.String("user_id", user.ID),
				logging.ErrorAttr(resolveErr),
			)
		} else {
			tenantID = tenant.SanitizeID(strings.TrimSpace(resolved))
		}
		if tenantID != "" {
			landingCompanyID = s.canonicalLoginCompanyID(ctx, user, tenantID)
			roleCtx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: landingCompanyID})
			if scopedRole, scopedErr := s.userRepo.GetEffectiveRoleForUser(roleCtx, user.ID); scopedErr != nil {
				return nil, logging.LogInfraErrorAndReturn(
					ctx, "auth.refresh.role_resolution_failed", "auth.service", "resolve_role", scopedErr,
				)
			} else if scopedRole != "" {
				role = scopedRole
			}
		}
	}

	if err := s.enforceIsolationGuard(ctx, role, user.RoleType, tenantID, expectedTenantID); err != nil {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.refresh.host_mismatch",
			"auth.service",
			"host_isolation",
			platformauth.ErrInvalidToken,
		)
	}

	// Try enriched identity
	identity := &Identity{
		TenantID:   tenantID,
		Role:       role,
		EmployeeID: user.EmployeeID,
	}
	scopedCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: landingCompanyID})
	ri, err := s.resolvedRoleIdentity(scopedCtx, user, "auth.refresh.role_resolution_failed")
	if err != nil {
		return nil, err
	}
	if ri != nil {
		if strings.TrimSpace(ri.RoleType) != "" {
			identity.Role = strings.TrimSpace(ri.RoleType)
		}
		identity.CompanyID = ri.CompanyID
		identity.BaseRoleType = ri.BaseRoleType
		identity.RoleID = ri.RoleID
		identity.WarehouseIDs, identity.Others = ri.WarehouseIDs, ri.Others
	}
	if identity.Role == "" {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.refresh.role_resolution_empty",
			"auth.service",
			"resolve_role",
			platformauth.ErrInvalidToken,
		)
	}
	applyLoginCompanyFallback(identity, landingCompanyID)

	user.RoleType = identity.Role
	return identity, nil
}

// resolvedRoleIdentity reads the user's role with its branches and further
// roles. A failed read stops the sign-in: a token without them would carry a
// branch-limited role with no limit. An operator holds none.
func (s *Service) resolvedRoleIdentity(ctx context.Context, user *types.User, event string) (*authrepo.ResolvedRoleIdentity, error) {
	ri, err := s.userRepo.GetResolvedRoleIdentity(ctx, user.ID)
	if err != nil && !isPlatformAdminUser(user) {
		return nil, logging.LogInfraErrorAndReturn(ctx, event, "auth.service", "resolve_role_identity", err)
	}
	return ri, nil
}

// applyLoginCompanyFallback sets CompanyID from the canonical landing company
// when role resolution returns a tenant-level role without a company.
func applyLoginCompanyFallback(identity *Identity, defaultCompanyID string) {
	if identity == nil || strings.TrimSpace(identity.CompanyID) != "" {
		return
	}
	if cid := strings.TrimSpace(defaultCompanyID); cid != "" {
		identity.CompanyID = cid
	}
}

func (s *Service) enforceIsolationGuard(
	ctx context.Context,
	role, baseRoleType, effectiveTenantID, expectedTenantID string,
) error {
	isPlatformAdmin := tenant.IsPlatformAdminRole(role) || tenant.IsPlatformAdminRole(baseRoleType)
	if expectedTenantID != "" && isPlatformAdmin {
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.platform_admin_host_forbidden",
			"auth.service",
			"host_isolation",
			apperr.PlatformAdminWrongSurface(
				"platform admin accounts must sign in using the dedicated platform admin URL",
				"",
			),
		)
	}
	if expectedTenantID != "" && effectiveTenantID != expectedTenantID && !tenant.IsPlatformAdminRole(role) {
		return logging.LogDomainErrorAndReturn(ctx, "auth.login.tenant_host_mismatch", "auth.service", "host_isolation",
			apperr.Forbidden("unauthorized workspace access; please use your assigned workspace URL"))
	}
	return nil
}

func NormalizeTenantWorkspaceInput(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func tenantWorkspaceHostCandidates(normalized, appBaseURL string) []string {
	if normalized == "" {
		return nil
	}
	seen := map[string]struct{}{}
	var out []string
	add := func(h string) {
		h = strings.TrimSpace(strings.ToLower(h))
		if h == "" {
			return
		}
		if _, ok := seen[h]; ok {
			return
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	add(normalized)
	if !strings.Contains(normalized, ".") {
		add(normalized + ".localhost")
		add(normalized + ".linearbits.com") // legacy product domain
		if baseDomain := platformhttp.TenantBaseDomain(appBaseURL); baseDomain != "" {
			add(normalized + "." + baseDomain)
		}
	}
	if strings.Contains(normalized, ".") {
		parts := strings.Split(normalized, ".")
		if len(parts) > 0 && parts[0] != "" {
			add(parts[0])
		}
	}
	return out
}
