package repository

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const defaultForUpdateLockTimeout = 5 * time.Second

// applyForUpdateLockTimeout sets a transaction-local lock_timeout so FOR UPDATE
// queries fail fast instead of blocking request threads indefinitely.
func applyForUpdateLockTimeout(ctx context.Context, q db.DBTX, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = defaultForUpdateLockTimeout
	}
	_, err := q.Exec(
		ctx,
		fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", timeout.Milliseconds()),
	)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "db.entity.lock_timeout_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "repository.applyForUpdateLockTimeout"),
			slog.String(logging.FieldFailureStep, "set_local"),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
		)
		return fmt.Errorf("set lock_timeout: %w", err)
	}
	return nil
}
