package repository

import (
	"context"
	"log/slog"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// droppedFilterSeen remembers which (table, field, kind) drops were logged.
var droppedFilterSeen sync.Map

// logDroppedFilter records that a filter, rule or facet named a column the
// table does not have and was left out of the query, so the list came back
// without it. Pages name fields they compute themselves, and internal callers
// share one filter across tables, so this is not refused; it is logged once per
// table and field so that a list that is quietly unfiltered can be found.
func logDroppedFilter(ctx context.Context, table, field, kind string) {
	key := table + "\x00" + field + "\x00" + kind
	if _, seen := droppedFilterSeen.LoadOrStore(key, struct{}{}); seen {
		return
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "db.entity.filter.unknown_column_dropped",
		slog.String("table", table),
		slog.String("field", field),
		slog.String("kind", kind),
	)
}
