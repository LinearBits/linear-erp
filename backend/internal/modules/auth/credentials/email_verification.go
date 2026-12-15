package credentials

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const emailVerifyTokenTTL = 24 * time.Hour

// SendEmailVerification marks the user as unverified, generates a single-use
// verification token (the same token store as password reset) and emails a
// confirmation link. Used for self-signup (tenant bootstrap) accounts.
func (s *Service) SendEmailVerification(ctx context.Context, userID string) error {
	if userID == "" {
		return apperr.Validation("user_id is required")
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return apperr.Internal("lookup user for email verification", err)
	}
	baseURL, token, err := s.newVerificationToken(ctx, user, "")
	if err != nil {
		return err
	}

	// Explicit false (not NULL) opts the account into the login gate.
	unverified := false
	updated := *user
	updated.IsVerified = &unverified
	if err := s.userRepo.Update(ctx, &updated); err != nil {
		return apperr.Internal("mark user unverified", err)
	}

	s.deliverVerificationToken(ctx, &updated, baseURL, token)
	return nil
}

// ResendVerificationEmail re-sends the confirmation link. Anti-enumeration:
// silently succeeds for unknown emails and already-verified accounts.
func (s *Service) ResendVerificationEmail(ctx context.Context, email, appURLOverride string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return apperr.Validation("email is required")
	}
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil
		}
		return apperr.Internal("lookup user for verification resend", err)
	}
	// On a tenant host the found user must belong to that tenant.
	if scope := tenant.FromContext(ctx); scope.TenantID != "" && user.TenantID != scope.TenantID {
		return nil // anti-enumeration: silently succeed
	}
	if user.IsVerified == nil || *user.IsVerified {
		return nil
	}
	return s.sendVerificationToken(ctx, user, appURLOverride)
}

// VerifyEmail consumes a verification token and marks the account verified.
// VerifyEmail confirms the address behind a verification link and returns it,
// so the sign-in page can prefill it even on another device.
func (s *Service) VerifyEmail(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", apperr.Validation("token is required")
	}
	ctx, user, err := s.consumeAuthToken(ctx, TokenEmailVerify, token)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", apperr.Validation("verification link is invalid or has expired")
	}
	verified := true
	user.IsVerified = &verified
	if err := s.userRepo.Update(ctx, user); err != nil {
		return "", apperr.Internal("mark user verified", err)
	}

	logging.LogSecurityEvent(
		ctx, slog.LevelInfo,
		"auth.email_verify.succeeded",
		"email_verified",
		slog.String("user_id", user.ID),
	)
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "email_verified", nil)
	return user.Email, nil
}

// sendVerificationToken issues a confirmation link and emails it. Without
// email delivery the account could never be confirmed, so it is an error.
func (s *Service) sendVerificationToken(ctx context.Context, user *types.User, appURLOverride string) error {
	baseURL, token, err := s.newVerificationToken(ctx, user, appURLOverride)
	if err != nil {
		return err
	}
	s.deliverVerificationToken(ctx, user, baseURL, token)
	return nil
}

func (s *Service) newVerificationToken(ctx context.Context, user *types.User, appURLOverride string) (string, string, error) {
	baseURL := s.emailBaseURL(ctx, user, appURLOverride)
	if s.email == nil || !s.email.Available() || baseURL == "" {
		return "", "", apperr.ServiceUnavailable("email confirmation is not available: email delivery is not configured")
	}
	token, err := s.issueAuthToken(ctx, TokenEmailVerify, user, emailVerifyTokenTTL)
	if err != nil {
		return "", "", err
	}
	return baseURL, token, nil
}

func (s *Service) deliverVerificationToken(ctx context.Context, user *types.User, baseURL, token string) {
	logging.DomainEvent(ctx, "auth.email_verify.token_generated", slog.String("user_id", user.ID))
	s.sendVerificationEmailAsync(ctx, user.Email, platformemail.NotificationData{
		Title:      "Confirm your email address",
		Message:    fmt.Sprintf("Hi %s, confirm your email address to finish setting up your ERP Escape account. This link expires in 24 hours.", conv.CoalesceString(user.FullName, user.Email)),
		ActionURL:  baseURL + "/verify-email?token=" + token,
		ActionText: "Verify email",
	})
}

func (s *Service) sendVerificationEmailAsync(
	parent context.Context,
	email string,
	payload platformemail.NotificationData,
) {
	s.sendEmailAsync(parent, "email_verify_send", "auth.email_verify.email_failed", func(ctx context.Context) error {
		return s.email.SendNotification(ctx, email, payload)
	})
}

// sendEmailAsync runs send in the background: a request that has mail to send
// must answer as fast as one that has none, or the response time tells a known
// address from an unknown one.
func (s *Service) sendEmailAsync(
	parent context.Context,
	operation, failEvent string,
	send func(context.Context) error,
) {
	if s.email == nil || !s.email.Available() {
		return
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		defer logging.Recover(parent, "auth."+operation)
		workerCtx, cancel := context.WithTimeout(
			tenant.DetachedScopeContext(parent, "auth", operation, tenant.FromContext(parent)),
			30*time.Second,
		)
		defer cancel()
		if err := send(workerCtx); err != nil {
			logging.InfraEvent(workerCtx, slog.LevelWarn, failEvent, logging.ErrorAttr(err))
		}
	}()
}
