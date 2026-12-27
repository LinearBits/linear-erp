package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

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

// begunTx is a transaction that knows when it began.
type begunTx struct {
	pgx.Tx
	at time.Time
}

// BegunAt returns tx with the time taken right before it began, for TxBegan.
func BegunAt(tx pgx.Tx, at time.Time) pgx.Tx { return begunTx{Tx: tx, at: at} }

// TxBegan is when the transaction of ctx began: what was committed before then,
// it reads. ok is false outside a transaction and when nobody took the time.
func TxBegan(ctx context.Context) (at time.Time, ok bool) {
	tx, ok := TxFromContext(ctx).(begunTx)
	return tx.at, ok
}

// Querier returns the active transaction from ctx when running inside WithTx,
// or falls back to pool.
func Querier(ctx context.Context, pool Pool) DBTX {
	if tx := TxFromContext(ctx); tx != nil {
		return tx
	}
	return pool
}

// WithoutTx is ctx outside the transaction it carries, for a write that has to
// stay when that one is undone. Such a write takes a second connection while
// the transaction holds the first, so it must be short and must not touch rows
// the transaction has locked.
func WithoutTx(ctx context.Context) context.Context {
	return context.WithValue(ctx, txContextKey{}, nil)
}
