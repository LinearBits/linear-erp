package testutil

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type noopTx struct{}

func (noopTx) Commit(ctx context.Context) error   { return nil }
func (noopTx) Rollback(ctx context.Context) error { return nil }

// NoOpTxManager runs WithTx callbacks without an outer transaction (unit tests).
type NoOpTxManager struct{}

// WithTx implements [domainrepo.TxManager].
func (NoOpTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, noopTx{})
}

// WithSerializableTx implements [domainrepo.TxManager].
func (NoOpTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, noopTx{})
}
