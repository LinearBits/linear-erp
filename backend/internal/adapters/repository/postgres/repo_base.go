package postgres

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// RepoBase embeds a pool and exposes the shared Querier helper so modules do
// not re-declare identical querier() methods.
type RepoBase struct {
	Pool db.Pool
}

// Querier returns the active transaction from ctx when present, otherwise Pool.
func (b RepoBase) Querier(ctx context.Context) db.DBTX {
	return Querier(ctx, b.Pool)
}

// ReadCtx marks ctx for read-replica routing when the pool supports it.
func (b RepoBase) ReadCtx(ctx context.Context) context.Context {
	return ReadQueryCtx(ctx, b.Pool)
}
