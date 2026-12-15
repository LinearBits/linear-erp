package credentials

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// HashCost is the bcrypt work factor used for all password hashes produced
// by this service. NIST SP 800-63B / OWASP recommend a minimum cost of 10;
// 12 provides an ~4x slowdown over the default (cost 10) with negligible UX
// impact on modern hardware (~250 ms per hash).
const HashCost = 12

func (s *Service) SendPasswordResetEmail(ctx context.Context, email, appURLOverride string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return apperr.Validation("email is required")
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil
		}
		return apperr.Internal("lookup user for password reset", err)
	}
	// On a tenant host the found user must belong to that tenant.
	if scope := tenant.FromContext(ctx); scope.TenantID != "" && user.TenantID != scope.TenantID {
		return nil // anti-enumeration: silently succeed
	}
	// A LinearBits member signs in through LinearBits only: a password set
	// here would open a second way in that LinearBits does not control.
	if user.LinearBitsMember {
		return nil
	}

	token, err := s.issueAuthToken(ctx, TokenPasswordReset, user, passwordResetTokenTTL)
	if err != nil {
		return err
	}
	logging.DomainEvent(ctx, "auth.password_reset.token_generated", slog.String("user_id", user.ID))
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "password_reset_request", map[string]any{"email": email})
	if baseURL := s.emailBaseURL(ctx, user, appURLOverride); baseURL != "" {
		reset := platformemail.PasswordResetData{
			ResetURL:  baseURL + "/reset-password?token=" + token,
			UserName:  user.FullName,
			ExpiresIn: "1 hour",
		}
		s.sendEmailAsync(ctx, "password_reset_send", "auth.password_reset.email_failed", func(ctx context.Context) error {
			return s.email.SendPasswordReset(ctx, email, reset)
		})
	}
	return nil
}

// accountSetupTokenTTL is how long a new account's set-password link lives:
// as long as a company invitation, since both bring a new person in.
const accountSetupTokenTTL = 7 * 24 * time.Hour

// SendAccountSetupEmail invites a user an administrator just created to choose
// their password: the invitation email, with a week-long single-use link to
// the set-password page. It reports whether an email was queued (false when
// mail or the app address is not configured).
func (s *Service) SendAccountSetupEmail(ctx context.Context, user *types.User, inviterName string) (bool, error) {
	if user == nil || strings.TrimSpace(user.Email) == "" {
		return false, apperr.Validation("user is required")
	}
	baseURL := s.emailBaseURL(ctx, user, "")
	if baseURL == "" || s.email == nil || !s.email.Available() {
		return false, nil
	}
	token, err := s.issueAuthToken(ctx, TokenPasswordReset, user, accountSetupTokenTTL)
	if err != nil {
		return false, err
	}
	companyName, err := s.userRepo.GetCompanyDisplayName(ctx, user.DefaultCompanyID)
	if err != nil || strings.TrimSpace(companyName) == "" {
		companyName = "your team"
	}
	invite := platformemail.InvitationData{
		CompanyName:   companyName,
		InviterName:   inviterName,
		InviteURL:     baseURL + "/reset-password?token=" + token + "&welcome=1",
		RecipientName: user.FullName,
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "account_setup_email", map[string]any{"email": user.Email})
	s.sendEmailAsync(ctx, "account_setup_send", "auth.account_setup.email_failed", func(ctx context.Context) error {
		return s.email.SendInvitation(ctx, user.Email, invite)
	})
	return true, nil
}

// passwordChangeAttemptLimit caps wrong current-password guesses per user so a
// stolen session cannot brute-force the password it would need to lock the
// owner out.
const (
	passwordChangeAttemptLimit  = 5
	passwordChangeAttemptWindow = 15 * time.Minute
)

// passwordFieldError is a 422, never a 401: the client treats every 401 as an
// expired session and would sign the user out for a mistyped password.
func passwordFieldError(field, reason, msg string) error {
	return apperr.Validation(msg).WithDetails(map[string]any{"field": field, "reason": reason})
}

func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	audit := func(user *types.User, reason string) {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "password_change_failed", map[string]any{"reason": reason})
	}
	if userID == "" || oldPassword == "" || newPassword == "" {
		if userID != "" {
			audit(nil, "missing_required_fields")
		}
		return apperr.Validation("old_password and new_password are required")
	}
	if newPassword == oldPassword {
		audit(nil, "password_unchanged")
		return passwordFieldError("new_password", "password_unchanged", "new password must be different from the current password")
	}
	if err := validation.PasswordStrength(newPassword); err != nil {
		audit(nil, "weak_password")
		var ae *apperr.AppError
		if errors.As(err, &ae) {
			return ae.WithDetails(map[string]any{"field": "new_password", "reason": "weak_password"})
		}
		return err
	}
	attempts := credentialFailureLimit{key: "auth:change_password:" + userID, limit: passwordChangeAttemptLimit}
	if err := s.checkCredentialFailureLimits(ctx, passwordChangeAttemptWindow, attempts); err != nil {
		audit(nil, "rate_limited")
		return err
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		audit(nil, "user_not_found")
		if errors.Is(err, types.ErrUserNotFound) {
			return apperr.NotFound("user", userID)
		}
		return apperr.Internal("lookup user for password change", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		s.recordCredentialFailure(ctx, passwordChangeAttemptWindow, attempts)
		audit(user, "invalid_current_password")
		return passwordFieldError("old_password", "invalid_current_password", "current password is incorrect")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), HashCost)
	if err != nil {
		return apperr.Internal("hash new password", err)
	}
	user.PasswordHash = string(hash)
	if err := s.userRepo.UpdatePassword(ctx, user); err != nil {
		audit(user, "update_failed")
		return apperr.Internal("update password", err)
	}
	if err := s.sessions.RevokeAllUserCredentials(ctx, userID); err != nil {
		audit(user, "credential_revoke_failed")
		return err
	}
	if err := s.RevokePasswordResetLinks(ctx, userID); err != nil {
		audit(user, "credential_revoke_failed")
		return err
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "password_change", nil)
	return nil
}

// RevokePasswordResetLinks ends every reset or account set-up link the user
// was sent. Once the password (or the address the links went to) changes
// another way, an older link must not set the password again.
func (s *Service) RevokePasswordResetLinks(ctx context.Context, userID string) error {
	if err := s.tokens.Revoke(ctx, TokenPasswordReset, userID); err != nil {
		return apperr.Internal("revoke password reset links", err)
	}
	return nil
}

func (s *Service) ResetUserPassword(ctx context.Context, resetToken, newPassword string) error {
	_, err := s.ResetUserPasswordWithEmail(ctx, resetToken, newPassword)
	return err
}

// ResetUserPasswordWithEmail is ResetUserPassword that also names the
// address whose password was set, so the sign-in page after a reset (often
// opened from a mail app on another device) can be filled in.
func (s *Service) ResetUserPasswordWithEmail(ctx context.Context, resetToken, newPassword string) (string, error) {
	if resetToken == "" || newPassword == "" {
		return "", apperr.Validation("reset_token and new_password are required")
	}

	if err := validation.PasswordStrength(newPassword); err != nil {
		return "", err
	}
	ctx, user, err := s.consumeAuthToken(ctx, TokenPasswordReset, resetToken)
	if err != nil {
		return "", err
	}
	if user == nil || user.LinearBitsMember {
		return "", errInvalidResetToken()
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), HashCost)
	if err != nil {
		return "", apperr.Internal("hash new password", err)
	}
	user.PasswordHash = string(hash)
	if err := s.userRepo.UpdatePassword(ctx, user); err != nil {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "password_reset_failed", map[string]any{"reason": "update_failed"})
		return "", apperr.Internal("update password", err)
	}
	if err := s.sessions.RevokeAllUserCredentials(ctx, user.ID); err != nil {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "password_reset_failed", map[string]any{"reason": "credential_revoke_failed"})
		return "", err
	}
	// The person just proved they own the address: a sign-in lockout from
	// earlier wrong guesses ends with the new password.
	if unlocker, ok := s.lockout.(interface{ RecordSuccess(context.Context, string) }); ok {
		unlocker.RecordSuccess(ctx, strings.ToLower(strings.TrimSpace(user.Email)))
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "password_reset", map[string]any{"sessions_revoked": true})
	return user.Email, nil
}

// errInvalidResetToken never echoes the token: error messages reach logs.
func errInvalidResetToken() error { return apperr.NotFoundMsg("reset token is invalid or has expired") }

const passwordResetTokenTTL = time.Hour

// issueAuthToken generates a single-use token of kind for user, stores its
// hash and returns the raw token for the emailed link.
func (s *Service) issueAuthToken(ctx context.Context, kind TokenKind, user *types.User, ttl time.Duration) (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", apperr.Internal("generate "+string(kind)+" token", err)
	}
	token := hex.EncodeToString(tokenBytes)
	if err := s.tokens.Issue(ctx, kind, user.ID, user.TenantID, authTokenHash(token), time.Now().Add(ttl)); err != nil {
		return "", apperr.Internal("store "+string(kind)+" token", err)
	}
	return token, nil
}

// consumeAuthToken uses up a token of kind and returns its holder's user
// together with a context scoped to that user. The user is nil when the token
// is unknown, expired or already used.
func (s *Service) consumeAuthToken(ctx context.Context, kind TokenKind, token string) (context.Context, *types.User, error) {
	holder, ok, err := s.tokens.Consume(ctx, kind, authTokenHash(token))
	if err != nil {
		return ctx, nil, apperr.Internal("consume "+string(kind)+" token", err)
	}
	if !ok {
		return ctx, nil, nil
	}
	ctx = holderContext(ctx, holder)
	user, err := s.userRepo.FindByID(ctx, holder.UserID)
	if err != nil {
		s.audit.Write(auditscope.ContextForAudit(ctx, nil), "Auth", holder.UserID, string(kind)+"_failed", map[string]any{"reason": "user_not_found"})
		// The account was deleted after the link was sent: the link is
		// simply no longer valid, not a server failure.
		if errors.Is(err, types.ErrUserNotFound) {
			return ctx, nil, nil
		}
		return ctx, nil, apperr.Internal("find user for "+string(kind), err)
	}
	return ctx, user, nil
}

// VerifyAccountPassword checks the current password of the account registered
// to email, in any tenant. Failures count against the same per-email budget
// as login, so this cannot be used to guess a password around the lockout.
func (s *Service) VerifyAccountPassword(ctx context.Context, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if s.lockout != nil {
		if err := s.lockout.Check(ctx, email); err != nil {
			return err
		}
	}
	user, err := s.userRepo.FindByEmail(tenant.WithScope(ctx, tenant.Scope{}), email)
	if err != nil && !errors.Is(err, types.ErrUserNotFound) {
		return apperr.Internal("look up account", err)
	}
	if err != nil || user.PasswordHash == "" ||
		bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		if s.lockout != nil {
			s.lockout.RecordFailure(ctx, email)
		}
		return apperr.Forbidden("incorrect password for this account")
	}
	return nil
}
