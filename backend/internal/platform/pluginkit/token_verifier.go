package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

// TokenVerifier is the single JWT-verification contract that HTTP auth
// middleware depends on, so authentication (like authorization via
// AuthorizationPort/PermissionEngine) is DI-based rather than a hard
// dependency on the concrete platform/authcore.JWTManager type.
//
// The concrete implementation is platform/authcore.JWTManager; the
// composition root injects it once at boot.
type TokenVerifier interface {
	// ValidateToken verifies tokenString and returns its claims, or an error
	// if the token is missing, malformed, expired, or otherwise invalid.
	ValidateToken(ctx context.Context, tokenString string) (*claims.Claims, error)
}
