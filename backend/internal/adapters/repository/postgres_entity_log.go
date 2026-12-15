package repository

import (
	"context"
	"errors"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"

	"github.com/jackc/pgx/v5/pgconn"
)

func logEntityAttrFailure(ctx context.Context, event, location, step, attr, value string, err error) {
	// Two writers meeting on one row (serialization failure, deadlock) is
	// contention the transaction manager retries, not a fault of the query.
	level := slog.LevelError
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01") {
		level = slog.LevelWarn
	}
	logging.InfraEvent(
		ctx, level, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String(attr, value),
	)
}
