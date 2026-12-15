package crud

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// BulkStatusRepository is an optional interface that repositories may implement
// to support atomic multi-row status updates in a single SQL statement.
// When not implemented, BulkUpdateStatus falls back to individual Update calls.
type BulkStatusRepository interface {
	BulkUpdateStatus(ctx context.Context, entity, status string, ids []string, updatedAt time.Time) (int64, error)
}

// BulkUpdateStatus sets status on up to 500 rows identified by ids.
// Uses a single UPDATE … WHERE id = ANY($1) when the repo supports it,
// otherwise falls back to per-row Update calls.
func (s *CRUDService) BulkUpdateStatus(
	ctx context.Context,
	status string,
	ids []string,
) (int64, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "BulkUpdateStatus"+s.cfg.EntityName)
	if len(ids) == 0 {
		return 0, nil
	}
	const maxBatch = 500
	if len(ids) > maxBatch {
		ids = ids[:maxBatch]
	}

	if bsr, ok := s.repo.(BulkStatusRepository); ok {
		updated, err := bsr.BulkUpdateStatus(ctx, s.cfg.EntityName, status, ids, time.Now())
		if err != nil {
			return 0, logging.LogAndReturn(ctx, "crud.bulk_status.failed", err)
		}
		return updated, nil
	}

	// A voidable document is money. A mid-loop failure would leave some rows
	// updated and others not, so that path is refused unless the repository
	// can update them in one statement.
	if entitypolicy.DeleteStrategyFor(s.cfg.EntityName) == entitypolicy.DeleteRejectVoid {
		return 0, fmt.Errorf("bulk status for %s requires an atomic update", s.cfg.EntityName)
	}

	// Fallback: loop
	var updated int64
	for _, id := range ids {
		if _, err := s.Update(ctx, id, map[string]any{"status": status}); err != nil {
			return updated, fmt.Errorf("crud bulk status update id=%s: %w", id, err)
		}
		updated++
	}
	return updated, nil
}
