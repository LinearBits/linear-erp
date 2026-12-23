package session

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RunLoginPostActions runs post-login side effects (role sync).
// Decision-table post-actions were removed; keep only deterministic sync.
func (s *Service) RunLoginPostActions(ctx context.Context, identity *Identity, user *types.User) {
	if identity == nil || user == nil {
		return
	}
	s.syncLoginUserRole(ctx, identity, user)
	// The workspace opens where the token is: the stored session names the
	// signed-in company and role, not the last one the browser used.
	s.persistCurrentSessionRole(ctx, user, identity)
}

// syncLoginUserRole persists the resolved login role into user_roles when the JWT
// role has no matching user_roles row yet.
func (s *Service) syncLoginUserRole(ctx context.Context, identity *Identity, user *types.User) {
	role := strings.ToLower(strings.TrimSpace(resolveLoginRole(identity, user)))
	if role == "" || tenant.IsPlatformAdminRole(role) {
		return
	}
	tenantID := strings.TrimSpace(identity.TenantID)
	if tenantID == "" {
		return
	}
	companyID := strings.TrimSpace(identity.CompanyID)
	lookupCtx := tenant.ContextForOwnRoleRowsLookup(ctx, tenant.Scope{
		TenantID:  tenantID,
		CompanyID: companyID,
		UserID:    user.ID,
		Role:      role,
	})
	existing, err := s.roles.FindActiveUserRole(lookupCtx, user.ID, tenantID, companyID, role)
	if err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.find_user_role_failed",
			slog.String("user_id", user.ID),
			slog.String("tenant_id", tenantID),
			slog.String("role", role),
			logging.ErrorAttr(err),
		)
		return
	}
	if existing != nil {
		return
	}
	if err := s.roles.EnsureUserRole(entitlements.Unlimited(ctx), user.ID, role, tenantID, companyID); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.ensure_user_role_failed",
			slog.String("user_id", user.ID),
			slog.String("tenant_id", tenantID),
			slog.String("role", role),
			logging.ErrorAttr(err),
		)
	}
}
