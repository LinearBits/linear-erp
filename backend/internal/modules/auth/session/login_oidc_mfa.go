package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SSO sign-in honours the account's MFA like password sign-in does. The IdP's
// one-time code cannot be presented twice, so when a code is needed the
// callback answers 403 with details {reason: "mfa_required", mfa_challenge}
// instead of a session; the challenge (signed, five minutes, single use,
// bound to the account and its tenant) and an authenticator or recovery code
// are then sent to POST /auth/oidc/mfa to finish the sign-in.

// OIDCMFARequiredReason marks an SSO sign-in waiting for an MFA code.
const OIDCMFARequiredReason = "mfa_required"

const oidcMFAChallengeAction = "oidc_mfa_challenge"

// oidcChallengeIdentity is the SSO identity a challenge finishes signing in;
// Link asks for it to be bound to the account once MFA passes.
type oidcChallengeIdentity struct {
	Issuer  string `json:"i"`
	Subject string `json:"s"`
	Link    bool   `json:"l,omitempty"`
}

// requireOIDCMFA applies the account's MFA to an SSO sign-in that carries no
// code: nil when none is required, the enrollment refusal when one must be
// set up first, otherwise an mfa_required refusal carrying a challenge.
func (s *Service) requireOIDCMFA(
	ctx context.Context,
	user *authtypes.User,
	identity *Identity,
	expectedTenantID, email string,
	link oidcChallengeIdentity,
	opts authtypes.LoginOptions,
) error {
	opts.MFAToken = ""
	err := s.enforceLoginMFA(ctx, user, identity, expectedTenantID, email, opts)
	if err == nil || !errors.Is(err, authtypes.ErrMFARequired) {
		return err
	}
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && strings.HasPrefix(appErr.Message, MFAEnrollmentRequiredReason) {
		return err // no authenticator yet: set one up, then sign in again
	}
	resource, encErr := json.Marshal(link)
	if encErr != nil {
		return apperr.Internal("encode sso challenge", encErr)
	}
	token, issueErr := approval.Issue(user.ID, identity.TenantID, "", approval.Binding{
		Action:     oidcMFAChallengeAction,
		ResourceID: base64.RawURLEncoding.EncodeToString(resource),
	}, time.Now())
	if issueErr != nil {
		return logging.LogInfraErrorAndReturn(ctx, "auth.oidc.mfa_challenge_issue_failed", "auth.service", "issue_mfa_challenge", issueErr)
	}
	logging.LogSecurityEvent(ctx, slog.LevelInfo, "auth.oidc.mfa_required", "mfa_challenge_issued",
		slog.String("user_id", user.ID))
	return &mfaRequiredError{AppError: apperr.Forbidden("multi-factor authentication is required").WithDetails(map[string]any{
		"reason":        OIDCMFARequiredReason,
		"mfa_challenge": identity.TenantID + ":" + token,
	})}
}

// CompleteOIDCMFA finishes an SSO sign-in held for MFA: challenge is the one
// the callback returned and code an authenticator or recovery code.
func (s *Service) CompleteOIDCMFA(
	ctx context.Context,
	challenge, code, tenantWorkspace, expectedTenantID string,
	opts authtypes.LoginOptions,
) (*authtypes.LoginResult, error) {
	ctx = logging.WithOperation(ctx, "auth", "CompleteOIDCMFA")
	expectedTenantID = strings.TrimSpace(expectedTenantID)
	invalid := apperr.Unauthorized("the sign-in has expired; sign in with your identity provider again")

	tenantID, token, ok := strings.Cut(strings.TrimSpace(challenge), ":")
	if !ok || token == "" || strings.TrimSpace(code) == "" {
		return nil, invalid
	}
	claims, err := approval.Verify(token, tenantID, "", time.Now())
	if err != nil || claims.Action != oidcMFAChallengeAction {
		return nil, invalid
	}
	var link oidcChallengeIdentity
	if raw, decErr := base64.RawURLEncoding.DecodeString(claims.ResourceID); decErr != nil || json.Unmarshal(raw, &link) != nil {
		return nil, invalid
	}

	user, err := s.userRepo.FindByIDForAuth(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: claims.ApproverUserID}), claims.ApproverUserID)
	if err != nil {
		if errors.Is(err, authtypes.ErrUserNotFound) {
			return nil, invalid
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "auth.oidc.mfa_user_lookup_failed", "auth.service", "find_user", err)
	}
	email := strings.ToLower(strings.TrimSpace(user.Email))
	if err := s.checkLockout(ctx, email); err != nil {
		return nil, err
	}
	if err := checkUserStatus(ctx, user, s); err != nil {
		return nil, err
	}
	identity, err := s.resolveTenantAndRole(ctx, user, tenantWorkspace, expectedTenantID)
	if err != nil {
		return nil, err
	}
	if identity.TenantID != tenantID {
		return nil, invalid
	}
	if err := s.checkTenantLive(ctx, identity.TenantID); err != nil {
		return nil, err
	}
	if !opts.IsAdminSurface && isPlatformAdminIdentity(identity, user) {
		return nil, platformAdminWrongSurfaceError(ctx)
	}
	if opts.IsAdminSurface && !isPlatformAdminIdentity(identity, user) {
		return nil, tenantUserAdminSurfaceError(ctx)
	}

	opts.MFAToken = code
	if err := s.enforceLoginMFA(ctx, user, identity, expectedTenantID, email, opts); err != nil {
		return nil, err
	}
	if _, err := approval.Consume(ctx, token, tenantID, "", approval.Binding{
		Action: oidcMFAChallengeAction, ResourceID: claims.ResourceID,
	}, time.Now()); err != nil {
		return nil, invalid
	}
	if link.Link {
		linkCtx := ctx
		if scope := tenant.FromContext(ctx); identity.TenantID != "" && scope.TenantID != identity.TenantID {
			scope.TenantID = identity.TenantID
			linkCtx = tenant.WithScope(ctx, scope)
		}
		if err := s.userRepo.LinkOIDCIdentity(linkCtx, user.ID, link.Issuer, link.Subject); err != nil {
			logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.oidc.link_rejected", "identity_conflict",
				slog.String("user_id", user.ID), logging.ErrorAttr(err))
			return nil, authtypes.ErrInvalidCredentials
		}
	}
	if s.lockout != nil {
		s.lockout.RecordSuccess(ctx, email)
	}
	return s.finishOIDCLogin(ctx, user, identity, opts)
}

// finishOIDCLogin issues the session of a verified SSO sign-in.
func (s *Service) finishOIDCLogin(
	ctx context.Context,
	user *authtypes.User,
	identity *Identity,
	opts authtypes.LoginOptions,
) (*authtypes.LoginResult, error) {
	accessToken, refreshToken, err := s.generateTokens(ctx, user, identity)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "auth.oidc.token_generation_failed", "auth.service", "generate_tokens", err)
	}
	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.oidc.update_last_login_failed",
			slog.String("user_id", user.ID), logging.ErrorAttr(err))
	}
	logging.LogSecurityEvent(ctx, slog.LevelInfo, "auth.oidc.succeeded", "login_complete",
		slog.String("user_id", user.ID))
	s.persistCurrentSessionRole(ctx, user, identity)
	return s.buildLoginResult(ctx, user, accessToken, refreshToken, identity.TenantID, identity, opts), nil
}
