package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// eventQueueRow selects the runs of the ERP event trigger queue. It is the
// exact predicate of the partial indexes created by migration 000111.
const eventQueueRow = `input_params ? '` + wftypes.EventTriggerInputKey + `'`

// notEventQueueRow keeps the reservation rules of the other start paths (the
// stale-run reaper, the reclaim of a dead idempotency reservation) off queue
// rows: a queued run waits in submitted for as long as the backlog needs, and
// the queue alone decides when one of its runs is dead. input_params is NULL
// for a run started without input.
const notEventQueueRow = `NOT COALESCE(` + eventQueueRow + `, false)`

// ClaimEventTriggerExecution atomically takes one submitted ERP event run and
// moves it to executing. Tenants are served fairly: the run claimed is the
// oldest one of the tenant with the fewest runs executing right now, so one
// tenant's burst of events waits behind nothing but its own cap, and a tenant
// already running maxPerTenant runs (whatever started them) is passed over
// until one finishes. The caller must use a bypass scope so pending runs from
// every tenant are visible to the worker.
func (s *WorkflowStore) ClaimEventTriggerExecution(ctx context.Context, maxPerTenant int) (*wftypes.WorkflowExecution, error) {
	const q = `WITH executing AS (
		SELECT tenant_id, COUNT(*) AS n FROM workflow_executions
		WHERE status = $2 AND deleted_at IS NULL
		GROUP BY tenant_id
	), next_run AS (
		SELECT e.id FROM workflow_executions e
		LEFT JOIN executing x ON x.tenant_id = e.tenant_id
		WHERE e.status = $1 AND e.deleted_at IS NULL AND e.` + eventQueueRow + `
		  AND COALESCE(x.n, 0) < $3
		ORDER BY COALESCE(x.n, 0), e.created_at, e.id
		FOR UPDATE OF e SKIP LOCKED LIMIT 1
	)
	UPDATE workflow_executions e
	SET status = $2, started_at = COALESCE(e.started_at, NOW()), updated_at = NOW()
	FROM next_run WHERE e.id = next_run.id
	RETURNING e.id, e.workflow_id, e.tenant_id::text, e.company_id, e.mode,
		COALESCE(e.retry_of, ''), COALESCE(e.runtime_version, ''),
		e.input_params, COALESCE(e.deduplication_key, ''), e.created_at,
		e.updated_at, e.started_at, COALESCE(e.entity_type, ''), COALESCE(e.entity_id, '')`
	var run wftypes.WorkflowExecution
	var input []byte
	err := s.querier(ctx).QueryRow(ctx, q, wftypes.StatusSubmitted, wftypes.StatusExecuting, maxPerTenant).Scan(
		&run.ID, &run.WorkflowID, &run.TenantID, &run.CompanyID, &run.Mode,
		&run.RetryOf, &run.RuntimeVersion,
		&input, &run.DeduplicationKey, &run.CreatedAt,
		&run.UpdatedAt, &run.StartedAt, &run.EntityType, &run.EntityID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim event trigger execution: %w", err)
	}
	if err := json.Unmarshal(input, &run.Input); err != nil {
		return nil, fmt.Errorf("claim event trigger execution %s: unmarshal input: %w", run.ID, err)
	}
	run.Status = wftypes.StatusExecuting
	return &run, nil
}

// CountExecutingRuns counts the tenant's runs in progress, whatever started
// them: the per-tenant concurrency cap is checked against it before a run
// starts.
func (s *WorkflowStore) CountExecutingRuns(ctx context.Context, tenantID string) (int, error) {
	const q = `SELECT COUNT(*) FROM workflow_executions
		WHERE tenant_id = $1 AND status = $2 AND deleted_at IS NULL`
	var n int
	if err := s.querier(ctx).QueryRow(ctx, q, tenantID, wftypes.StatusExecuting).Scan(&n); err != nil {
		return 0, fmt.Errorf("count executing runs: %w", err)
	}
	return n, nil
}

// MarkInterruptedEventTriggers surfaces runs whose worker disappeared. A graph
// may have committed side effects before interruption, so replay is manual.
func (s *WorkflowStore) MarkInterruptedEventTriggers(ctx context.Context, staleBefore time.Time) (int64, error) {
	const q = `UPDATE workflow_executions
	SET status = $1, error = $2, ended_at = NOW(), updated_at = NOW()
	WHERE status = $3 AND deleted_at IS NULL AND updated_at < $4
	  AND ` + eventQueueRow
	ct, err := s.querier(ctx).Exec(ctx, q,
		wftypes.StatusError,
		"event trigger execution was interrupted; review side effects before retrying",
		wftypes.StatusExecuting,
		staleBefore,
	)
	if err != nil {
		return 0, fmt.Errorf("mark interrupted event trigger executions: %w", err)
	}
	return ct.RowsAffected(), nil
}
