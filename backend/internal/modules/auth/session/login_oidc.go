package session

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// OIDCIdentity carries the IdP-verified issuer/subject pair plus the verified email.
type OIDCIdentity struct {
	Issuer  string
	Subject string
	Email   string
}

// LoginWithOIDCIdentity completes login using issuer+subject as the primary key,
// falling back to verified email only to link an existing account on first SSO sign-in.
func (s *Service) LoginWithOIDCIdentity(
	ctx context.Context,
	identity OIDCIdentity,
	tenantWorkspace, expectedTenantID string,
	opts ...authtypes.LoginOptions,
) (*authtypes.LoginResult, error) {
	var loginOpts authtypes.LoginOptions
	if len(opts) > 0 {
		loginOpts = opts[0]
	}
	issuer := strings.TrimRight(strings.TrimSpace(identity.Issuer), "/")
	subject := strings.TrimSpace(identity.Subject)
	email := strings.ToLower(strings.TrimSpace(identity.Email))
	ctx = logging.WithOperation(ctx, "auth", "LoginWithOIDCIdentity")
	expectedTenantID = strings.TrimSpace(expectedTenantID)

	if issuer == "" || subject == "" || email == "" {
		return nil, authtypes.ErrInvalidCredentials
	}

	linkByEmail := false
	user, err := s.userRepo.FindByOIDCSubject(ctx, issuer, subject)
	if err != nil {
		if !errors.Is(err, authtypes.ErrUserNotFound) {
			return nil, logging.LogInfraErrorAndReturn(ctx, "auth.oidc.lookup_failed", "auth.service", "find_by_subject", err)
		}
		// Binding an existing account by email trusts the IdP's email claim;
		// IdPs that omit email_verified let any directory user claim a
		// colleague's address, so require the explicit assertion.
		if !loginOpts.OIDCEmailVerified {
			logging.LogSecurityEvent(ctx, slog.LevelWarn, "auth.oidc.failed", "email_not_verified",
				slog.String("email_hash", logging.EventID(email)),
			)
			return nil, authtypes.ErrInvalidCredentials
		}
		user, err = s.userRepo.FindByEmail(ctx, email)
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
		linkByEmail = true
	}

	if err := checkUserStatus(ctx, user, s); err != nil {
		return nil, err
	}

	resolved, err := s.resolveTenantAndRole(ctx, user, tenantWorkspace, expectedTenantID)
	if err != nil {
		return nil, logging.LogDomainErrorAndReturn(
			ctx,
			"auth.oidc.tenant_resolution_failed",
			"auth.service",
			"resolve_tenant_and_role",
			err,
		)
	}

	if err := s.checkTenantLive(ctx, resolved.TenantID); err != nil {
		return nil, err
	}

	if !loginOpts.IsAdminSurface && isPlatformAdminIdentity(resolved, user) {
		return nil, platformAdminWrongSurfaceError(ctx)
	}
	if loginOpts.IsAdminSurface && !isPlatformAdminIdentity(resolved, user) {
		return nil, tenantUserAdminSurfaceError(ctx)
	}

	// MFA comes before the SSO link: an account is bound to a new identity
	// only by a sign-in that passed every factor.
	if err := s.requireOIDCMFA(ctx, user, resolved, expectedTenantID, email,
		oidcChallengeIdentity{Issuer: issuer, Subject: subject, Link: linkByEmail}, loginOpts); err != nil {
		return nil, err
	}

	// Persist the new SSO link only after status and tenant checks passed.
	if linkByEmail {
		linkCtx := ctx
		if scope := tenant.FromContext(ctx); resolved.TenantID != "" && scope.TenantID != resolved.TenantID {
			scope.TenantID = resolved.TenantID
			linkCtx = tenant.WithScope(ctx, scope)
		}
		if linkErr := s.userRepo.LinkOIDCIdentity(linkCtx, user.ID, issuer, subject); linkErr != nil {
			logging.LogSecurityEvent(
				ctx,
				slog.LevelWarn,
				"auth.oidc.link_rejected",
				"identity_conflict",
				slog.String("user_id", user.ID),
				logging.ErrorAttr(linkErr),
			)
			return nil, logging.LogDomainErrorAndReturn(
				ctx,
				"auth.oidc.identity_conflict",
				"auth.service",
				"link_identity",
				authtypes.ErrInvalidCredentials,
			)
		}
	}
	return s.finishOIDCLogin(ctx, user, resolved, loginOpts)
}
