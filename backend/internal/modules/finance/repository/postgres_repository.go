package repository

import (
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"

	"context"
	"log/slog"
)

func financeRepoInfraLogLevel(err error) slog.Level {
	if logging.IsContextCanceled(err) {
		return slog.LevelInfo
	}
	return slog.LevelError
}

func logFinanceRepoInfra(ctx context.Context, event, location, step string, err error) {
	if err == nil {
		return
	}
	logging.InfraEvent(
		ctx,
		financeRepoInfraLogLevel(err),
		event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
	)
}

type PostgresRepository struct {
	*postgres.BaseRepository[types.Invoice]
	postgres.RepoBase
}

func NewRepository(pool db.Pool) *PostgresRepository {
	return &PostgresRepository{
		BaseRepository: postgres.NewBaseRepository[types.Invoice](pool, "invoices"),
		RepoBase:       postgres.RepoBase{Pool: pool},
	}
}

func (r *PostgresRepository) BulkCreate(ctx context.Context, items []types.Invoice) error {
	return r.BaseRepository.BulkCreate(ctx, items)
}

func (r *PostgresRepository) BulkUpdate(ctx context.Context, items []types.Invoice) error {
	return r.BaseRepository.BulkUpdate(ctx, items)
}
