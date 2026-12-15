package payroll

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type payrollTestTx struct{ pgx.Tx }

func (payrollTestTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("SELECT 1"), nil
}
func (payrollTestTx) Commit(context.Context) error   { return nil }
func (payrollTestTx) Rollback(context.Context) error { return nil }

type payrollTestTxManager struct{}

func (payrollTestTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	tx := payrollTestTx{}
	return fn(db.ContextWithTx(ctx, tx), tx)
}

func (manager payrollTestTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return manager.WithTx(ctx, fn)
}
