package session

import (
	"context"
	"log/slog"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RevokeAllTenantTokens bulk-invalidates every active token for all users in
// the tenant: their refresh tokens and their access-token epoch. It pages
// through users via the user repository, then logs the result. It backs forced JWT
// rotation on a compromise signal.
//
// The caller is responsible for ensuring platform/tenant-admin authorization
// before invoking this method.
func (s *Service) RevokeAllTenantTokens(ctx context.Context, tenantID string) (int, error) {
	if tenantID == "" {
		return 0, apperr.Validation("tenant_id is required")
	}

	const pageSize = 500
	var (
		offset  int
		revoked int
	)

	for {
		users, _, err := s.userRepo.ListByTenant(ctx, tenantID, pageSize, offset)
		if err != nil {
			return revoked, apperr.Wrap("list tenant users for token rotation", err)
		}
		for _, u := range users {
			if u.ID == "" {
				continue
			}
			// Refresh tokens too: with only the access-token epoch moved, every
			// session would mint a fresh access token on its next refresh.
			if err := s.RevokeAllUserCredentials(ctx, u.ID); err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.jwt_rotate.revoke_user_failed",
					slog.String("user_id", u.ID),
					slog.String("tenant_id", tenantID),
					logging.ErrorAttr(err),
				)
				continue
			}
			revoked++
		}
		if len(users) < pageSize {
			break
		}
		offset += pageSize
	}

	s.audit.Write(ctx, "Auth", tenantID, "jwt_rotate_all", map[string]any{
		"users_revoked": revoked,
	})

	logging.InfraEvent(
		ctx, slog.LevelInfo, "auth.jwt_rotate.completed",
		slog.String("tenant_id", tenantID),
		slog.Int("users_revoked", revoked),
	)
	return revoked, nil
}
