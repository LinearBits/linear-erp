package db

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type txContextKey struct{}

// TxFromContext extracts the active pgx.Tx from context. Returns nil if none.
func TxFromContext(ctx context.Context) pgx.Tx {
	if ctx == nil {
		return nil
	}
	v := ctx.Value(txContextKey{})
	if v == nil {
		return nil
	}
	tx, ok := v.(pgx.Tx)
	if !ok {
		lctx := logging.WithOperation(ctx, "repo", "transaction")
		logging.InfraEvent(
			lctx, slog.LevelWarn, "tx.context.type_mismatch",
			slog.String("actual_type", fmt.Sprintf("%T", v)),
		)
		return nil
	}
	return tx
}

// ContextWithTx adds a pgx.Tx to the context so repositories can participate
// in the transaction.
func ContextWithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txContextKey{}, tx)
}

// Querier returns the active transaction from ctx when running inside WithTx,
// or falls back to pool.
func Querier(ctx context.Context, pool Pool) DBTX {
	if tx := TxFromContext(ctx); tx != nil {
		return tx
	}
	return pool
}
