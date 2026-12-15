package repository

import (
	"context"
	"time"
)

// ListExpiredLogicProcessWaits returns the recovery fields of the waiting
// runs whose wait deadline is at or before now, ordered by ID for stable
// keyset pagination, from the primary. The deadline is the wait_deadline
// column, written with the run whenever it parks
// (ProcessRunCheckpoint.WaitDeadline) and found through its partial index; a
// run that waits without a time limit has none and is never listed.
func (s *LogicStore) ListExpiredLogicProcessWaits(ctx context.Context, now time.Time, limit int, afterID string) ([]ProcessRunScope, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `SELECT tenant_id, company_id, COALESCE(started_by,''), id, status, updated_at
		FROM logic_process_runs
		WHERE status = 'waiting' AND id > $1
		  AND wait_deadline <= $2
		ORDER BY id ASC
		LIMIT $3`
	rows, err := s.querier(ctx).Query(ctx, q, afterID, now, limit)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listexpiredlogicprocesswaits_failed", "workflow.repository.LogicStore.ListExpiredLogicProcessWaits", "exec", err)
		return nil, err
	}
	defer rows.Close()
	var out []ProcessRunScope
	for rows.Next() {
		var scoped ProcessRunScope
		if err := rows.Scan(&scoped.TenantID, &scoped.CompanyID, &scoped.StartedBy, &scoped.ID, &scoped.Status, &scoped.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, scoped)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listexpiredlogicprocesswaits.rows_err", "workflow.repository.LogicStore.ListExpiredLogicProcessWaits", "rows_err", err)
		return nil, err
	}
	return out, nil
}
