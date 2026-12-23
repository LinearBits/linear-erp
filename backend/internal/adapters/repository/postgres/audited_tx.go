package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// WithAudit makes a change and writes its audit entry in one transaction (the
// active one of ctx when there is one): neither stands without the other. change
// runs with that transaction on its context and returns nil when nothing changed.
func WithAudit(ctx context.Context, pool db.Pool, change func(ctx context.Context) (*audit.Entry, error)) error {
	return RunInTx(ctx, pool, func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)
		entry, err := change(txCtx)
		if err != nil || entry == nil {
			return err
		}
		return audit.Insert(txCtx, tx, *entry)
	})
}
