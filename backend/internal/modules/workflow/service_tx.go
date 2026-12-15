package workflow

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// runInTx runs fn in one transaction on the module's pool, joining the
// ambient transaction when ctx already carries one. Repository calls made with
// the context fn receives take part in it.
func (s *Service) runInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx))
	})
}
