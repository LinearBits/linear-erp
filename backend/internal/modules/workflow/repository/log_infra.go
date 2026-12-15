package repository

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// logWorkflowRepoInfra emits a structured infra failure before a repository return.
// Callers must still return the original error (including wrapped fmt.Errorf forms).
func logWorkflowRepoInfra(ctx context.Context, event, location, step string, err error) {
	if err == nil {
		return
	}
	logging.InfraEvent(
		ctx,
		logging.InfraLevel(err),
		event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
	)
}
