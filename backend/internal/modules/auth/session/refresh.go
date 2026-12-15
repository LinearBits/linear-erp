package session

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"go.opentelemetry.io/otel/codes"
)

// RefreshToken generates a fresh JWT for the given user.
func (s *Service) RefreshToken(ctx context.Context, userID string) (_ string, _ *types.User, err error) {
	ctx, span := observability.StartSpan(ctx, "auth.RefreshToken")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	user, err := s.userRepo.FindByIDForAuth(ctx, userID)
	if err != nil {
		return "", nil, apperr.Internal("get user", err)
	}
	if err := checkSessionUser(ctx, user, s); err != nil {
		return "", nil, err
	}
	if user.TenantID != "" {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: user.TenantID, UserID: user.ID})
	}

	role, err := s.userRepo.GetEffectiveRoleForUser(ctx, user.ID)
	if err != nil {
		return "", nil, apperr.Internal("resolve role", err)
	}

	tenantID := user.TenantID
	if err := s.checkTenantLive(ctx, tenantID); err != nil {
		return "", nil, err
	}
	if tenantID == "" && !tenant.IsPlatformAdminRole(role) {
		resolved, resolveErr := s.userRepo.ResolveTenantForUser(ctx, user.ID)
		if resolveErr != nil {
			return "", nil, apperr.Internal("resolve tenant", resolveErr)
		}
		if resolved != "" {
			tenantID = resolved
		}
		if tenantID == "" {
			return "", nil, apperr.Validation("user has no tenant assignment")
		}
	}

	token, err := s.jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(user.ID, tenantID, user.Email, role))
	if err != nil {
		return "", nil, apperr.Internal("generate token", err)
	}
	return token, user, nil
}
