package mfa

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Pre-login MFA enrollment. When a tenant requires MFA and the account has no
// authenticator, login verifies the password and then returns a short-lived,
// signed enrollment token instead of a session. The token lets that user (and
// only that user, only while no authenticator is enrolled) run the usual
// begin/confirm enrollment, after which they sign in with a code.

// IssueEnrollmentToken returns a login enrollment token for user, or "" when
// one cannot be issued.
func (s *Service) IssueEnrollmentToken(ctx context.Context, user *types.User, expectedTenantID string) string {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return ""
	}
	tenantID := loginTenantID(user, expectedTenantID)
	token, err := approval.Issue(user.ID, tenantID, "", enrollmentBinding(user.ID), time.Now())
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.mfa_enrollment_token.issue_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.mfa.IssueEnrollmentToken"),
		)
		return ""
	}
	return tenantID + ":" + token
}

func enrollmentBinding(userID string) approval.Binding {
	return approval.Binding{Action: approval.ActionMFAEnrollment, ResourceID: userID}
}

// resolveEnrollmentToken verifies an enrollment token and returns a context
// scoped to the token's tenant and user, plus the user. It refuses once the
// user has an authenticator, so a leaked token cannot replace one.
func (s *Service) resolveEnrollmentToken(ctx context.Context, raw string) (context.Context, *types.User, error) {
	invalid := apperr.Unauthorized("mfa enrollment session is invalid or has expired; sign in again")
	tenantID, token, ok := strings.Cut(strings.TrimSpace(raw), ":")
	if !ok || token == "" {
		return nil, nil, invalid
	}
	claims, err := approval.Verify(token, tenantID, "", time.Now())
	if err != nil || claims.Action != approval.ActionMFAEnrollment || claims.ResourceID != claims.ApproverUserID {
		return nil, nil, invalid
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: claims.ApproverUserID})
	user, err := s.users.FindByID(scoped, claims.ApproverUserID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, nil, invalid
		}
		return nil, nil, apperr.Wrap("find user", err)
	}
	if !identity.AccountUsable(user.IsActive, user.Status) {
		return nil, nil, apperr.Forbidden("account is not active")
	}
	if s.TwoFactorEnabled(scoped, user, tenantID) {
		return nil, nil, apperr.Conflict("an authenticator is already enrolled; sign in with its code")
	}
	return scoped, user, nil
}

// BeginLogin starts authenticator enrollment for a user holding a login
// enrollment token.
func (s *Service) BeginLogin(ctx context.Context, enrollmentToken string) (*types.MFAEnrollmentBeginResponse, error) {
	scoped, user, err := s.resolveEnrollmentToken(ctx, enrollmentToken)
	if err != nil {
		return nil, err
	}
	return s.Begin(scoped, user.ID)
}

// ConfirmLogin activates the authenticator for a user holding a login
// enrollment token. The token is spent on success.
func (s *Service) ConfirmLogin(ctx context.Context, enrollmentToken, code string) (*types.MFAEnrollmentStatus, error) {
	scoped, user, err := s.resolveEnrollmentToken(ctx, enrollmentToken)
	if err != nil {
		return nil, err
	}
	out, err := s.Confirm(scoped, user.ID, code)
	if err != nil {
		return nil, err
	}
	_, token, _ := strings.Cut(strings.TrimSpace(enrollmentToken), ":")
	if _, err := approval.Consume(scoped, token, tenant.FromContext(scoped).TenantID, "", enrollmentBinding(user.ID), time.Now()); err != nil {
		return nil, err
	}
	return out, nil
}
