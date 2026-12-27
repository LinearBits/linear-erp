package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// sessionDomainWriteKey marks a write that open, close, or the session field
// update is performing. A workflow node calling the entity service does not
// carry it, so that write is refused.
type sessionDomainWriteKey struct{}

func withSessionDomainWrite(ctx context.Context) context.Context {
	return crud.WithModuleWrite(context.WithValue(ctx, sessionDomainWriteKey{}, true))
}

func sessionDomainWrite(ctx context.Context) bool {
	ok, _ := ctx.Value(sessionDomainWriteKey{}).(bool)
	return ok
}
