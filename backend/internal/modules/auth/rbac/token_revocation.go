package rbac

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TokenRevoker ends a user's outstanding access tokens.
type TokenRevoker interface {
	RevokeUserTokens(ctx context.Context, userID string) error
}

// revokeAssignmentHolderTokens is revokeAccessTokens for the user an
// assignment row belongs to.
func (s *Service) revokeAssignmentHolderTokens(ctx context.Context, assignment map[string]any) {
	s.revokeAccessTokens(ctx, conv.AsString(assignment["auth_user_id"]))
}

// revokeAccessTokens ends the user's current access tokens once the role
// change is committed. An access token carries its role, so a demoted or
// revoked user would otherwise keep acting with the old role until the token
// expires; their next refresh issues a token with the role they now hold.
// Only a change one person makes to another's roles does this: the caller's
// own tokens would fail mid-session (nobody changes their own role), and a
// change with no caller is the sign-in's own role sync, whose token was just
// issued for the role it records.
func (s *Service) revokeAccessTokens(ctx context.Context, userID string) {
	userID = strings.TrimSpace(userID)
	callerID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if s.tokens == nil || userID == "" || callerID == "" || userID == callerID {
		return
	}
	revoke := func() {
		bg := context.WithoutCancel(ctx)
		if err := s.tokens.RevokeUserTokens(bg, userID); err != nil {
			logging.InfraEvent(bg, slog.LevelError, "auth.role_change.revoke_tokens_failed",
				slog.String("user_id", userID),
				slog.String(logging.FieldFailureLocation, "auth.rbac.revokeAccessTokens"),
				logging.ErrorAttr(err),
			)
		}
	}
	if !db.AfterCommit(ctx, revoke) {
		revoke()
	}
}
