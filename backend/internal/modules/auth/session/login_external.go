package session

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// LoginWithVerifiedEmail completes login for an identity already verified by an external provider (OIDC).
func (s *Service) LoginWithVerifiedEmail(
	ctx context.Context,
	email, tenantWorkspace, expectedTenantID string,
) (*authtypes.LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	ctx = logging.WithOperation(ctx, "auth", "LoginWithVerifiedEmail")
	expectedTenantID = strings.TrimSpace(expectedTenantID)

	if email == "" {
		return nil, authtypes.ErrInvalidCredentials
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, authtypes.ErrUserNotFound) {
			logging.LogSecurityEvent(
				ctx,
				slog.LevelWarn,
				"auth.oidc.failed",
				"user_not_found",
				slog.String("email_hash", logging.EventID(email)),
			)
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.oidc.user_not_found",
				"auth.service",
				"find_user",
				authtypes.ErrInvalidCredentials,
			)
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "auth.oidc.lookup_failed", "auth.service", "find_user", err)
	}

	if err := checkUserStatus(ctx, user, s); err != nil {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.oidc.user_status_check_failed",
			"auth.service",
			"user_status_check",
			err,
		)
	}

	identity, err := s.resolveTenantAndRole(ctx, user, tenantWorkspace, expectedTenantID)
	if err != nil {
		return nil, err
	}
	if err := s.checkTenantLive(ctx, identity.TenantID); err != nil {
		return nil, err
	}
	// A verified email is one factor: an account that needs MFA is refused
	// here (no code can be presented on this path).
	if err := s.enforceLoginMFA(ctx, user, identity, expectedTenantID, email, authtypes.LoginOptions{}); err != nil {
		return nil, err
	}

	accessToken, refreshToken, err := s.generateTokens(ctx, user, identity)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.oidc.token_generation_failed",
			"auth.service",
			"generate_tokens",
			err,
		)
	}

	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.oidc.update_last_login_failed",
			slog.String("user_id", user.ID),
			logging.ErrorAttr(err),
		)
	}

	logging.LogSecurityEvent(
		ctx,
		slog.LevelInfo,
		"auth.oidc.succeeded",
		"login_complete",
		slog.String("user_id", user.ID),
	)
	s.persistCurrentSessionRole(ctx, user, identity)
	return s.buildLoginResult(ctx, user, accessToken, refreshToken, identity.TenantID, identity), nil
}
