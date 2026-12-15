package http

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
)

func validateEntityReadScope(ctx context.Context, entity string) error {
	return validateEntityScope(ctx, entity, false)
}

func validateEntityWriteScope(ctx context.Context, entity string) error {
	return validateEntityScope(ctx, entity, true)
}

func validateEntityScope(ctx context.Context, entity string, write bool) error {
	return entityaccess.CheckScope(ctx, entity, write)
}
