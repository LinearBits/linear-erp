package authhttp

import (
	"log/slog"
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HandleRotateJWTTenant handles POST /auth/admin/jwt/rotate.
// It bulk-invalidates all active tokens for every user in the caller's tenant
// by advancing per-user revoke-before epochs to now.
func (h *AuthHandler) HandleRotateJWTTenant(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "jwt_rotate_tenant")
	if err := platformauth.CheckPermission(r.Context(), "users", platformauth.ActionAdmin); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	scope := tenant.FromContext(r.Context())
	tenantID := strings.TrimSpace(scope.TenantID)
	if tenantID == "" {
		platformhttp.RespondError(w, r, apperr.Forbidden("tenant context required"))
		return
	}
	// This signs out every user of every company of the workspace. The admin
	// of one company holds users:admin through the company_admin wildcard and
	// must not be able to end the owner's and the other companies' sessions.
	if !tenant.IsTenantAdminRole(scope.Role) && !scope.IsPlatformSuperUser() {
		platformhttp.RespondError(w, r, apperr.Forbidden("only a workspace owner can sign out the whole workspace"))
		return
	}

	ctx := logging.WithOperation(r.Context(), "auth", "jwt_rotate_tenant")
	revoked, err := h.sessions.RevokeAllTenantTokens(ctx, tenantID)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Wrap("rotate tenant JWT tokens", err))
		return
	}

	logging.InfraEvent(ctx, slog.LevelInfo, "auth.admin.jwt_rotate_tenant",
		slog.String(logging.FieldFailureLocation, "auth.handlers.rotate_jwt_tenant"),
		slog.String("module", "auth"),
		slog.String("operation", "jwt_rotate_tenant"),
		slog.String("tenant_id", tenantID),
		slog.String("actor", scope.UserID),
		slog.Int64("users_revoked", int64(revoked)),
	)

	platformhttp.WriteJSON(w, http.StatusOK, map[string]any{
		"rotated":       true,
		"users_revoked": revoked,
		"tenant_id":     tenantID,
	})
}
