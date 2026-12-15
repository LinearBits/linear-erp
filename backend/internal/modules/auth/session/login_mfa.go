package session

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func mfaEnforcementDisabled(ctx context.Context) bool {
	if strings.TrimSpace(os.Getenv("AUTH_DISABLE_MFA")) != "1" {
		return false
	}
	if config.ProcessEnv().IsDevelopment() {
		return true
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "auth.mfa.disable_ignored",
		slog.String(logging.FieldFailureLocation, "auth.mfaEnforcementDisabled"),
		slog.String(logging.FieldFailureReason, "auth_disable_mfa_outside_test_env"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		slog.String("config_key", "AUTH_DISABLE_MFA"),
	)
	return false
}

func workspaceAdminRole(role string, isPlatformAdmin bool) bool {
	if isPlatformAdmin {
		return true
	}
	r := strings.ToLower(strings.TrimSpace(role))
	switch r {
	case "tenant_admin", "admin", "owner", "workspace_admin":
		return true
	default:
		return strings.Contains(r, "admin")
	}
}

func (s *Service) enforceLoginMFA(
	ctx context.Context,
	user *authtypes.User,
	identity *Identity,
	expectedTenantID, email string,
	opts authtypes.LoginOptions,
) error {
	if mfaEnforcementDisabled(ctx) {
		return nil
	}

	isPlatformAdmin := identity != nil &&
		(identity.Role == "platform_admin" || identity.BaseRoleType == "platform_admin")
	role := ""
	if identity != nil {
		role = strings.TrimSpace(identity.Role)
		if role == "" {
			role = strings.TrimSpace(identity.BaseRoleType)
		}
	}

	// MFA is decided for the tenant the token will be issued for, not the
	// request host: on the apex domain the host has no tenant, but the login
	// still resolves (and signs into) the user's tenant.
	tenantID := expectedTenantID
	if identity != nil && identity.TenantID != "" {
		tenantID = identity.TenantID
	}

	twoFactorEnabled := s.mfa.TwoFactorEnabled(ctx, user, tenantID)
	mfaRequired := twoFactorEnabled
	if tenantID != "" && !twoFactorEnabled {
		policy, err := s.tenantMFAEnforcement(ctx, tenantID)
		if err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx, "auth.login.mfa_policy_lookup_failed", "auth.service", "tenant_mfa_policy", err,
			)
		}
		switch policy {
		case "all":
			mfaRequired = true
		case "admins":
			if workspaceAdminRole(role, isPlatformAdmin) {
				mfaRequired = true
			}
		}
	}

	if !mfaRequired {
		return nil
	}

	// Enforcement is on but this account has no authenticator enrolled: every
	// code would fail, so do not ask for one or count attempts toward lockout.
	// The password was verified, so hand back a short-lived enrollment token
	// the login page uses to set up an authenticator before signing in.
	if !twoFactorEnabled {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.login.mfa_enrollment_required", "mfa_not_enrolled",
			slog.String("user_id", user.ID),
		)
		appErr := apperr.Forbidden(
			"mfa_enrollment_required: multi-factor authentication is required for this account; set up an authenticator app to continue",
		)
		if token := s.mfa.IssueEnrollmentToken(ctx, user, tenantID); token != "" {
			appErr = appErr.WithDetails(map[string]any{
				"reason":           MFAEnrollmentRequiredReason,
				"enrollment_token": token,
			})
		}
		return &mfaRequiredError{AppError: appErr}
	}

	token := strings.TrimSpace(opts.MFAToken)
	if token == "" {
		return wrapMFARequired()
	}

	if !s.mfa.VerifyToken(ctx, user, tenantID, token) {
		// Count a wrong MFA code toward the account lockout so the second
		// authentication factor cannot be brute-forced once a password is known.
		// The lockout key (tenant, email) is the same one checkLockout enforces
		// at the top of Login, and RecordSuccess is now deferred until after MFA
		// passes, so these failures accumulate.
		if s.lockout != nil {
			s.lockout.RecordFailure(ctx, email)
		}
		logging.LogSecurityEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.mfa_failed",
			"invalid_mfa_code",
			slog.String("user_id", user.ID),
		)
		return apperr.Forbidden("invalid multi-factor authentication code")
	}
	return nil
}
