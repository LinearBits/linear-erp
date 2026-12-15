package session

import (
	"net/http"
	"sync"

	"golang.org/x/crypto/bcrypt"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"errors"
	"log/slog"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"go.opentelemetry.io/otel/codes"
)

// Login authenticates with email and password and issues tokens.
func (s *Service) Login(
	ctx context.Context,
	email, password string,
	tenantWorkspace, expectedTenantID string,
	opts ...authtypes.LoginOptions,
) (_ *authtypes.LoginResult, err error) {
	ctx, span := observability.StartSpan(ctx, "auth.Login")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	var loginOpts authtypes.LoginOptions
	if len(opts) > 0 {
		loginOpts = opts[0]
	}
	email = strings.ToLower(strings.TrimSpace(email))
	ctx = logging.WithOperation(ctx, "auth", "Login")
	expectedTenantID = strings.TrimSpace(expectedTenantID)

	// Account lockout (brute-force protection).
	if err := s.checkLockout(ctx, email); err != nil {
		s.events.LoginFailed(ctx, expectedTenantID, email, "", "account_locked")
		return nil, err
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, authtypes.ErrUserNotFound) {
			// Spend a bcrypt compare anyway so an unknown email answers as
			// slowly as a known one with a wrong password, and count the
			// failure the same way: otherwise only real accounts would reach
			// the lockout (and the CAPTCHA), which tells them apart.
			spendPasswordCompare(password)
			if s.lockout != nil {
				s.lockout.RecordFailure(ctx, email)
			}
			logging.LogSecurityEvent(
				ctx,
				slog.LevelWarn,
				"auth.login.failed",
				"user_not_found",
				slog.String("email_hash", logging.EventID(email)),
			)
			s.events.LoginFailed(ctx, expectedTenantID, email, "", "user_not_found")
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.user_not_found",
				"auth.service",
				"find_user",
				authtypes.ErrInvalidCredentials,
			)
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "auth.login.lookup_failed", "auth.service", "find_user", err)
	}

	// A refused sign-in of a known account belongs to its workspace even on a
	// host that names none, so the workspace's workflows can react to it.
	failedTenantID := expectedTenantID
	if failedTenantID == "" {
		failedTenantID = user.TenantID
	}

	// The password is checked first: without it a login attempt learns
	// nothing about the account (not whether it is suspended).
	if err := s.verifyPassword(ctx, user, password, email); err != nil {
		s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "invalid_credentials")
		return nil, err
	}

	if err := checkUserStatus(ctx, user, s); err != nil {
		reason := "user_status_denied"
		if errors.Is(err, authtypes.ErrUserSuspended) {
			reason = "user_suspended"
		} else if errors.Is(err, authtypes.ErrUserDeactivated) {
			reason = "user_deactivated"
		}
		s.events.LoginFailed(ctx, failedTenantID, email, user.ID, reason)
		return nil, err
	}

	if user.IsVerified != nil && !*user.IsVerified {
		s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "email_not_verified")
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.login.email_not_verified",
			"auth.service",
			"verification_check",
			authtypes.ErrEmailNotVerified,
		)
	}

	identity, err := s.resolveTenantAndRole(ctx, user, tenantWorkspace, expectedTenantID)
	if err != nil {
		// The event lands in the workspace whose address was used: an account
		// of another workspace is not named to it.
		failedUserID := user.ID
		if tenant.SanitizeID(user.TenantID) != tenant.SanitizeID(failedTenantID) {
			failedUserID = ""
		}
		s.events.LoginFailed(ctx, failedTenantID, email, failedUserID, "tenant_access_denied")
		if isWorkspaceDenial(err) {
			// The password matched, so saying so reveals nothing the main
			// site's sign-in would not: the person is sent to their own address.
			return nil, authtypes.ErrWrongWorkspace
		}
		return nil, err
	}

	if err := s.checkTenantLive(ctx, identity.TenantID); err != nil {
		s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "workspace_inactive")
		return nil, err
	}

	if !loginOpts.IsAdminSurface && isPlatformAdminIdentity(identity, user) {
		return nil, platformAdminWrongSurfaceError(ctx)
	}
	if loginOpts.IsAdminSurface && !isPlatformAdminIdentity(identity, user) {
		s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "admin_surface_forbidden")
		return nil, tenantUserAdminSurfaceError(ctx)
	}

	// Tenant and user MFA policy.
	if err := s.enforceLoginMFA(ctx, user, identity, expectedTenantID, email, loginOpts); err != nil {
		if errors.Is(err, authtypes.ErrMFARequired) {
			s.events.MFARequired(ctx, failedTenantID, user.ID, email)
			s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "mfa_required")
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.mfa_required",
				"auth.service",
				"mfa_verification",
				err,
			)
		} else if apperr.HTTPStatus(err) >= http.StatusInternalServerError {
			// The tenant's MFA policy could not be read: not a wrong code.
			return nil, err
		} else {
			// A non-"required" MFA error means an invalid code was supplied;
			// distinguish it so brute-force attempts are not mislabeled.
			s.events.LoginFailed(ctx, failedTenantID, email, user.ID, "mfa_invalid")
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.login.mfa_invalid",
				"auth.service",
				"mfa_verification",
				err,
			)
		}

	}

	// Reset the lockout counter only after BOTH password and MFA succeed, so a
	// correct password followed by repeated wrong MFA codes still accumulates
	// failures toward lockout (otherwise password-success would wipe the count
	// before the MFA guess was ever recorded, leaving MFA un-throttled).
	if s.lockout != nil {
		s.lockout.RecordSuccess(ctx, email)
	}

	accessToken, refreshToken, err := s.generateTokens(ctx, user, identity)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.login.token_generation_failed",
			"auth.service",
			"generate_tokens",
			err,
		)
	}

	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.login.update_last_login_failed",
			slog.String("user_id", user.ID),
			logging.ErrorAttr(err),
		)
	}

	logging.LogSecurityEvent(
		ctx,
		slog.LevelInfo,
		"auth.login.succeeded",
		"login_complete",
		slog.String("user_id", user.ID),
	)
	s.events.LoginSucceeded(ctx, identity.TenantID, identity.CompanyID, identity.Role, identity.EmployeeID, user.ID, email)
	s.RunLoginPostActions(ctx, identity, user)
	result := s.buildLoginResult(ctx, user, accessToken, refreshToken, identity.TenantID, identity, loginOpts)

	return result, nil
}

func platformAdminWrongSurfaceError(ctx context.Context) error {
	return logging.LogDomainErrorAndReturn(
		ctx,
		"auth.login.platform_admin_surface_forbidden",
		"auth.service",
		"host_isolation",
		apperr.PlatformAdminWrongSurface(
			"platform admin accounts must sign in using the dedicated platform admin URL",
			"",
		),
	)
}

// tenantUserAdminSurfaceError refuses any account but a platform operator on
// the platform admin host (a workspace account, or a self-signup setup_admin
// before onboarding) before any session is issued: the admin panel would turn
// it away anyway, and a session minted there would stay live behind the refusal.
func tenantUserAdminSurfaceError(ctx context.Context) error {
	return logging.LogDomainErrorAndReturn(
		ctx,
		"auth.login.admin_surface_forbidden",
		"auth.service",
		"host_isolation",
		apperr.Forbidden("Access denied. This panel is for platform administrators only."),
	)
}

func isPlatformAdminIdentity(identity *Identity, user *authtypes.User) bool {
	if identity != nil {
		if isPlatformAdminRole(identity.Role) || isPlatformAdminRole(identity.BaseRoleType) {
			return true
		}
	}
	if user != nil && isPlatformAdminRole(user.RoleType) {
		return true
	}
	return false
}

// RefreshWithToken exchanges a refresh token for new access and refresh
// tokens. Concurrent refreshes with the same token on this instance share one
// result; a duplicate reaching another instance receives the same successor
// (see validateRefreshToken).
func (s *Service) RefreshWithToken(
	ctx context.Context,
	refreshToken, expectedTenantID string,
) (_ *authtypes.LoginResult, err error) {
	ctx, span := observability.StartSpan(ctx, "auth.RefreshWithToken")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	v, err, _ := s.refreshSFGroup.Do(refreshTokenSFKey(refreshToken)+"\x00"+expectedTenantID, func() (any, error) {
		return s.refreshWithToken(ctx, refreshToken, expectedTenantID)
	})
	if err != nil {
		return nil, err
	}
	return v.(*authtypes.LoginResult), nil
}

func (s *Service) refreshWithToken(
	ctx context.Context,
	refreshToken, expectedTenantID string,
) (*authtypes.LoginResult, error) {
	ctx = logging.WithOperation(ctx, "auth", "RefreshWithToken")
	expectedTenantID, err := s.refreshWorkspaceTenant(ctx, strings.TrimSpace(expectedTenantID))
	if err != nil {
		return nil, err
	}
	if err := s.checkRefreshWorkspace(ctx, refreshToken, expectedTenantID); err != nil {
		return nil, err
	}

	rec, successor, err := s.validateRefreshToken(ctx, refreshToken)
	if err != nil {
		if errors.Is(err, authtypes.ErrRefreshReuse) {
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.refresh.validation_failed",
				"auth.service",
				"validate_refresh_token",
				err,
			)
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.refresh.validation_failed",
			"auth.service",
			"validate_refresh_token",
			err,
		)
	}

	// This request claimed the token unless a successor was handed back. When a
	// later step fails for a reason that is not the caller's, the claim is
	// given back, or the client's retry is taken for reuse and the family
	// revoked.
	release := func() {
		if successor != "" {
			return
		}
		if err := s.refreshStore.Release(context.WithoutCancel(ctx), refreshToken); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.refresh.release_failed",
				slog.String("family_id", rec.FamilyID), logging.ErrorAttr(err))
		}
	}

	user, err := s.userRepo.FindByID(ctx, rec.UserID)
	if err != nil {
		if !errors.Is(err, authtypes.ErrUserNotFound) {
			release()
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.refresh.user_lookup_failed",
			"auth.service",
			"find_user",
			platformauth.ErrInvalidToken,
		)
	}

	if err := checkSessionUser(ctx, user, s); err != nil {
		if revokeErr := s.refreshStore.RevokeFamily(ctx, rec.FamilyID); revokeErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.refresh.revoke_family_failed",
				slog.String("module", "auth"),
				slog.String("operation", "RefreshWithToken"),
				slog.String("failure_location", "auth.service.login_core"),
				slog.String("failure_step", "check_user_status"),
				slog.String("family_id", rec.FamilyID),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
				logging.ErrorAttr(revokeErr),
			)
		}
		if errors.Is(err, authtypes.ErrUserSuspended) {
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.refresh.suspended",
				"auth.service",
				"status_check",
				authtypes.ErrUserSuspended,
			)
		}
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.refresh.inactive_or_deleted",
			"auth.service",
			"status_check",
			platformauth.ErrInvalidToken,
		)
	}

	identity, err := s.resolveTenantAndRoleForRefresh(ctx, user, rec.TenantID, rec.CompanyID, expectedTenantID)
	if err != nil {
		if !errors.Is(err, platformauth.ErrInvalidToken) {
			release()
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"auth.refresh.identity_resolution_failed",
			"auth.service",
			"resolve_tenant_role",
			err,
		)
	}

	// A suspended or deleted workspace gets no new token, as it gets no
	// sign-in: the session ends here instead of living on as a token every
	// request then refuses.
	if err := s.checkTenantLive(ctx, identity.TenantID); err != nil {
		if errors.Is(err, authtypes.ErrWorkspaceSuspended) || errors.Is(err, authtypes.ErrWorkspaceDeleted) {
			if revokeErr := s.refreshStore.RevokeFamily(ctx, rec.FamilyID); revokeErr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "auth.refresh.revoke_family_failed",
					slog.String("family_id", rec.FamilyID), logging.ErrorAttr(revokeErr))
			}
			return nil, logging.LogDomainErrorAndReturn(ctx, "auth.refresh.workspace_not_live", "auth.service", "workspace_status", err)
		}
		release()
		return nil, err
	}

	identity.SessionID = rec.FamilyID
	accessToken, err := s.issueAccessToken(ctx, user, identity)
	if err != nil {
		release()
		return nil, err
	}
	newRefreshToken := successor
	if newRefreshToken == "" {
		newRefreshToken, err = s.rotateRefreshToken(ctx, rec, refreshToken, identity.TenantID, identity.CompanyID)
		if err != nil {
			release()
			return nil, logging.LogInfraErrorAndReturn(ctx, "auth.refresh.token_rotation_failed", "auth.service", "rotate_tokens", err)
		}
	}

	s.touchTrackedSession(ctx, user, identity)
	logging.DomainEvent(ctx, "auth.refresh.succeeded", slog.String("user_id", user.ID))
	result := s.buildLoginResult(ctx, user, accessToken, newRefreshToken, identity.TenantID, identity)
	s.events.RefreshSucceeded(ctx, identity.TenantID, user.ID)
	return result, nil
}

// dummyPasswordHash is compared against on the unknown-email path. Its cost
// matches stored password hashes (bcrypt cost 12).
var dummyPasswordHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("linearbits-timing-equaliser"), 12)
	if err != nil {
		panic(err)
	}
	return hash
})

func spendPasswordCompare(password string) {
	_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
}

// isWorkspaceDenial reports a login refused because the account does not
// belong to the requested workspace (not an infrastructure failure, and not
// the platform-admin surface redirect, which the login page acts on).
func isWorkspaceDenial(err error) bool {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && appErr.ErrorCode == apperr.ErrCodePlatformAdminWrongSurface {
		return false
	}
	return errors.Is(err, authtypes.ErrWorkspaceAccessDenied) || apperr.HTTPStatus(err) == http.StatusForbidden
}
