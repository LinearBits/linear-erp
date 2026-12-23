package plugincaps

import (
	"context"
	"errors"
)

// UserContextResolver is an optional extension of AuthorizationPort: a context
// that carries another user's own active role in the tenant/company instead of
// the caller's. Every context-scoped check made with it (CheckPermission,
// PassesDataScope, ApplyDataScopeToFilters, the field-permission strippers)
// then evaluates that user. An automated job that acts for a user, such as a
// scheduled workflow run acting for its owner, resolves it once and runs under
// it.
type UserContextResolver interface {
	ContextForUser(ctx context.Context, req AuthorizeRequest) (context.Context, error)
}

// ErrUserContextUnavailable is returned when the authorization port cannot
// resolve another user's context; callers must fail closed.
var ErrUserContextUnavailable = errors.New("authorization: another user's context is unavailable")

// ContextForUser resolves the context of req.UserID (Resource and Action are
// ignored) through port, failing closed when the port does not support it.
func ContextForUser(ctx context.Context, port AuthorizationPort, req AuthorizeRequest) (context.Context, error) {
	resolver, ok := port.(UserContextResolver)
	if !ok || resolver == nil {
		return nil, ErrUserContextUnavailable
	}
	return resolver.ContextForUser(ctx, req)
}

// UserMayOpen reports whether req.UserID's own roles show them this record of
// entity, for a notice about it. It is false when that cannot be told.
func UserMayOpen(ctx context.Context, port AuthorizationPort, req AuthorizeRequest, entity string, row map[string]any) bool {
	userCtx, err := ContextForUser(ctx, port, req)
	if err != nil || userCtx == nil {
		return false
	}
	return CheckEntityPermission(WithSilentPermissionCheck(userCtx), port, entity, ActionView) == nil && port.PassesDataScope(userCtx, entity, row)
}
