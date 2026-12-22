package session

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"golang.org/x/crypto/bcrypt"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) checkLockout(ctx context.Context, email string) error {
	if s.lockout != nil {
		if err := s.lockout.Check(ctx, email); err != nil {
			logging.LogSecurityEvent(
				ctx,
				slog.LevelWarn,
				"auth.login.lockout",
				"account_locked",
				slog.String("email_hash", logging.EventID(email)),
			)
			return logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.lockout_check_failed",
				"auth.service",
				"lockout_check",
				err,
			)
		}
	}
	return nil
}

func checkUserStatus(ctx context.Context, user *authtypes.User, s *Service) error {
	if user == nil {
		return authtypes.ErrInvalidCredentials
	}
	if user.PosOnly {
		return apperr.Forbidden("POS-only staff accounts can sign in on paired POS terminals only")
	}
	if user.IsActive != nil && !*user.IsActive {
		return authtypes.ErrUserDeactivated
	}
	// The per-request check, refresh, the till and API keys refuse the same
	// accounts (identity.AccountUsable); the status only picks the answer.
	if identity.AccountStatusUsable(user.Status) {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(user.Status)) {
	case "suspended":
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.suspended",
			"auth.service",
			"status_check",
			authtypes.ErrUserSuspended,
		)
	case "deleted", "banned":
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.deleted",
			"auth.service",
			"status_check",
			authtypes.ErrInvalidCredentials,
		)
	}
	return logging.LogDomainErrorAndReturn(
		ctx,
		"auth.login.inactive",
		"auth.service",
		"status_check",
		authtypes.ErrUserDeactivated,
	)
}

func checkSessionUser(ctx context.Context, user *authtypes.User, s *Service) error {
	if err := checkUserStatus(ctx, user, s); err != nil {
		return err
	}
	if user.IsVerified != nil && !*user.IsVerified {
		return authtypes.ErrEmailNotVerified
	}
	return nil
}

func (s *Service) verifyPassword(
	ctx context.Context,
	user *authtypes.User,
	password, email string,
) error {
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		if s.lockout != nil {
			s.lockout.RecordFailure(ctx, email)
		}
		logging.LogSecurityEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.failed",
			"invalid_password",
			slog.String("user_id", user.ID),
		)
		return logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.password_check_failed",
			"auth.service",
			"password_check",
			authtypes.ErrInvalidCredentials,
		)
	}
	return nil
}

// persistCurrentSessionRole stores the company and role of the session in the
// user's current_session preference.
func (s *Service) persistCurrentSessionRole(ctx context.Context, user *authtypes.User, identity *Identity) {
	if user == nil || identity == nil || strings.TrimSpace(identity.TenantID) == "" {
		return
	}
	cs := authtypes.CurrentSession{
		TenantID:  identity.TenantID,
		CompanyID: identity.CompanyID,
		RoleType:  identity.Role,
	}
	raw, err := json.Marshal(cs)
	if err != nil {
		return
	}
	patch := authtypes.UserPreferencesPatch{CurrentSession: (*json.RawMessage)(&raw)}
	// A sign-in runs before the request has a workspace scope; the row is the
	// user's own, in the workspace the token names.
	scoped := tenant.WithScope(ctx, tenant.Scope{
		TenantID: identity.TenantID, CompanyID: identity.CompanyID, UserID: user.ID, Role: identity.Role,
	})
	if err := s.preferences.Sync(scoped, user, patch); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.session.persist_current_failed",
			slog.String("user_id", user.ID),
			logging.ErrorAttr(err),
		)
	}
}
