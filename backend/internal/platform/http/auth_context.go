package http

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// WithAuthenticatedClaimsContext attaches already-validated claims for protocols
// such as WebSocket upgrades that authenticate outside AuthMiddleware.
func WithAuthenticatedClaimsContext(ctx context.Context, claims *platformauth.Claims) context.Context {
	return withAuthenticatedClaimsContext(ctx, claims)
}

func withAuthenticatedClaimsContext(ctx context.Context, claims *platformauth.Claims) context.Context {
	if claims == nil {
		return ctx
	}
	ctx = context.WithValue(ctx, platformauth.ClaimsContextKey, claims)
	if claims.TenantID != "" {
		ctx = logging.WithTenantID(ctx, claims.TenantID)
	}
	if claims.CompanyID != "" {
		ctx = logging.WithCompanyID(ctx, claims.CompanyID)
	}
	if claims.UserID != "" {
		ctx = logging.WithUserID(ctx, claims.UserID)
	}
	logging.SetRequestLogIdentity(ctx, claims.TenantID, claims.CompanyID, claims.UserID)
	return ctx
}
