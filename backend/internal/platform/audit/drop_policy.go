package audit

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// logSubmitDrop emits a structured warning when an audit work item is dropped
// due to a saturated queue.
func logSubmitDrop(ctx context.Context, entityType string, stats Stats) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, "audit.submit_dropped",
		slog.String("entity_type", entityType),
		slog.Int64("dropped_total", stats.Dropped),
		slog.Int64("submitted_total", stats.Submitted),
		slog.Float64("drop_ratio", stats.DropRatio),
		slog.Int64("queue_depth", int64(stats.QueueDepth)),
		slog.Int64("queue_capacity", int64(stats.QueueCapacity)),
	)
}
