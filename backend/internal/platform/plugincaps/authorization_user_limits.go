package plugincaps

import (
	"context"
	"errors"
)

// UserRoleLimitsResolver is an optional extension of AuthorizationPort: the
// RBAC check plus role limits of another user (e.g. the manager behind an
// approval token) for resource/action, evaluated against that user's own
// active role in the tenant/company, never the caller's.
type UserRoleLimitsResolver interface {
	RoleLimitsForUser(ctx context.Context, req AuthorizeRequest) (RoleLimits, error)
}

// ErrUserRoleLimitsUnavailable is returned when the authorization port cannot
// resolve another user's role limits; callers must fail closed.
var ErrUserRoleLimitsUnavailable = errors.New("authorization: another user's role limits are unavailable")

// RoleLimitsForUser resolves req.UserID's role limits through port, failing
// closed when the port does not support it.
func RoleLimitsForUser(ctx context.Context, port AuthorizationPort, req AuthorizeRequest) (RoleLimits, error) {
	resolver, ok := port.(UserRoleLimitsResolver)
	if !ok || resolver == nil {
		return RoleLimits{}, ErrUserRoleLimitsUnavailable
	}
	return resolver.RoleLimitsForUser(ctx, req)
}
