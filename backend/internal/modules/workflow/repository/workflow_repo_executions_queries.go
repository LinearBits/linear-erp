package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// executionCols is the single-run projection scanExecution reads.
var executionCols = `e.id, e.workflow_id, e.status, COALESCE(e.error,''), COALESCE(d.data, '[]'),
	d.workflow_data, COALESCE(d.workflow_version_id,''), COALESCE(e.runtime_version,''),
	e.usage, e.started_at, e.ended_at, e.created_at, e.updated_at, COALESCE(workflows.name,''),
	e.mode, COALESCE(e.retry_of,''), e.input_params, COALESCE(e.deduplication_key,''),
	COALESCE(e.entity_type,''), COALESCE(e.entity_id,''), COALESCE(workflows.trigger,''), ` + executionEntityNameCol

// executionListCols leaves out the node results, the definition snapshot and
// the run input: the history list renders none of them and each can be megabytes.
var executionListCols = `e.id, e.workflow_id, e.status, COALESCE(e.error,''), '[]'::jsonb,
	NULL::jsonb, COALESCE(d.workflow_version_id,''), COALESCE(e.runtime_version,''),
	e.usage, e.started_at, e.ended_at, e.created_at, e.updated_at, COALESCE(workflows.name,''),
	e.mode, COALESCE(e.retry_of,''), NULL::jsonb, COALESCE(e.deduplication_key,''),
	COALESCE(e.entity_type,''), COALESCE(e.entity_id,''), COALESCE(workflows.trigger,''), ` + executionEntityNameCol

// executionEntityNameCol is the name of the record a run is about: read from
// the event payload of an event-started run (wftypes.RecordNameKeys), else
// from the parameters of a run started from a record by hand.
var executionEntityNameCol = func() string {
	parts := make([]string, 0, len(wftypes.RecordNameKeys)+1)
	for _, key := range wftypes.RecordNameKeys {
		parts = append(parts, fmt.Sprintf(`NULLIF(btrim(e.input_params->'%s'->'Payload'->>'%s'), '')`, wftypes.EventTriggerInputKey, key))
	}
	// A run started from a record by hand carries the record's name in its
	// parameters (workflowsvc.RunRecordNameParam).
	parts = append(parts, `NULLIF(btrim(e.input_params->'parameters'->>'entityName'), '')`)
	return `COALESCE(` + strings.Join(append(parts, `''`), ", ") + `)`
}()

const executionFrom = ` FROM workflow_executions e
	LEFT JOIN workflow_execution_data d ON d.execution_id = e.id
	JOIN workflows ON workflows.id = e.workflow_id`

// ReclaimExecution hands an idempotency reservation whose run died to a new
// delivery of the same key: the row at e.ID is reset to submitted with e's
// start fields when its key was released (ReleaseExecution or the stale-run
// reaper: failed, key cleared) or when it still claims to be running but has
// not sent a heartbeat for staleAfter. It reports false when the reservation
// is held by a live or finished run, which the caller must treat as a
// duplicate. Silence is measured on the database clock, the one that stamps
// every heartbeat, so a replica whose own clock is off cannot take over a live
// run. A run of the ERP event trigger queue is never reclaimed: it may wait
// in submitted for longer than staleAfter and belongs to the queue.
func (s *WorkflowStore) ReclaimExecution(ctx context.Context, e *wftypes.WorkflowExecution, staleAfter time.Duration) (bool, error) {
	input, err := marshalRunInput(e.Input)
	if err != nil {
		return false, err
	}
	reclaimed := false
	err = postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `UPDATE workflow_executions
		SET status = $1, error = NULL, usage = 0, started_at = NULL, ended_at = NULL,
		    mode = $2, retry_of = $3, input_params = $4, deduplication_key = $5,
		    runtime_version = $6, updated_at = NOW()
		WHERE id = $7 AND tenant_id = $8 AND company_id = $9 AND workflow_id = $10 AND deleted_at IS NULL
		  AND ` + notEventQueueRow + `
		  AND ((deduplication_key IS NULL AND status = $11)
		    OR (deduplication_key = $5 AND status IN ` + runningStatuses + `
		        AND updated_at < NOW() - make_interval(secs => $12)))`
		ct, err := tx.Exec(ctx, q,
			wftypes.StatusSubmitted, executionMode(e.Mode), nullable(e.RetryOf), nullableJSON(input),
			e.DeduplicationKey, nullable(e.RuntimeVersion),
			e.ID, e.TenantID, e.CompanyID, e.WorkflowID, wftypes.StatusError, staleAfter.Seconds(),
		)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.reclaim_failed", "workflow.repository.WorkflowStore.ReclaimExecution", "exec", err)
			return fmt.Errorf("reclaim execution: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return nil
		}
		reclaimed = true
		return upsertExecutionData(ctx, tx, e, "workflow.repository.WorkflowStore.ReclaimExecution")
	})
	return reclaimed, err
}

// FailStaleExecutions fails runs that still claim to be submitted or executing
// although their process is gone (no heartbeat for silentFor) or they have
// overrun every limit (started, or resumed after a wait, more than
// overrunAfter ago), and releases their idempotency key so a redelivery of the
// same trigger can run. Both ages are measured on the database clock:
// heartbeats are stamped by it, so the verdict does not depend on the clock of
// the replica that sweeps. It works across
// tenants and must be called from a platform context. At most limit runs are
// failed per call; it returns how many were. Runs of the ERP event trigger
// queue are left alone: a queued run waits in submitted until a worker claims
// it, and the queue recovers its own interrupted runs
// (MarkInterruptedEventTriggers) without releasing their key.
func (s *WorkflowStore) FailStaleExecutions(ctx context.Context, silentFor, overrunAfter time.Duration, limit int) (int, error) {
	const q = `UPDATE workflow_executions
		SET status = $1,
		    error = CASE WHEN updated_at < NOW() - make_interval(secs => $2) THEN $3 ELSE $4 END,
		    ended_at = COALESCE(ended_at, updated_at),
		    deduplication_key = NULL, updated_at = NOW()
		WHERE id IN (
			SELECT id FROM workflow_executions
			WHERE deleted_at IS NULL AND status IN ` + runningStatuses + `
			  AND ` + notEventQueueRow + `
			  AND (updated_at < NOW() - make_interval(secs => $2)
			    OR GREATEST(COALESCE(started_at, created_at), (input_params->>'` + resumedAtInputKey + `')::timestamptz)
			       < NOW() - make_interval(secs => $5))
			ORDER BY updated_at
			LIMIT $6
			FOR UPDATE SKIP LOCKED)`
	ct, err := s.querier(ctx).Exec(ctx, q,
		wftypes.StatusError, silentFor.Seconds(), wftypes.ErrorRunInterrupted, wftypes.ErrorRunOverran, overrunAfter.Seconds(), limit)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.fail_stale_failed", "workflow.repository.WorkflowStore.FailStaleExecutions", "exec", err)
		return 0, fmt.Errorf("fail stale executions: %w", err)
	}
	return int(ct.RowsAffected()), nil
}

// HasRunningExecution reports whether the workflow has a run started in the
// given mode that is still submitted or executing.
func (s *WorkflowStore) HasRunningExecution(ctx context.Context, workflowID, mode string) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT EXISTS (SELECT 1 FROM workflow_executions
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
		  AND mode = $4 AND status IN ` + runningStatuses + `)`
	var running bool
	if err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID, mode).Scan(&running); err != nil {
		return false, fmt.Errorf("check running executions: %w", err)
	}
	return running, nil
}

// HasExecutionSince reports whether a run of the workflow in the given mode
// was recorded at or after since, whatever became of it.
func (s *WorkflowStore) HasExecutionSince(ctx context.Context, workflowID, mode string, since time.Time) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT EXISTS (SELECT 1 FROM workflow_executions
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
		  AND mode = $4 AND created_at >= $5)`
	var recorded bool
	if err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID, mode, since).Scan(&recorded); err != nil {
		return false, fmt.Errorf("check recorded executions: %w", err)
	}
	return recorded, nil
}

// CancelExecution marks a submitted/executing execution as cancelled. A run of
// a private workflow the caller cannot see is reported as not found.
func (s *WorkflowStore) CancelExecution(ctx context.Context, execID string) (bool, error) {
	scope := tenant.FromContext(ctx)
	visibility, visibilityArgs := privateVisibilityClause(ctx, 4)
	visible := ` AND EXISTS (SELECT 1 FROM workflows WHERE workflows.id = workflow_executions.workflow_id` + visibility + `)`
	args := append([]any{execID, scope.TenantID, scope.CompanyID}, visibilityArgs...)

	const cancelQ = `UPDATE workflow_executions
		SET status = '` + wftypes.StatusCancelled + `', ended_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
		  AND status IN ` + runningStatuses
	ct, err := s.querier(ctx).Exec(ctx, cancelQ+visible, args...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.cancel_failed", "workflow.repository.WorkflowStore.CancelExecution", "exec", err)
		return false, fmt.Errorf("cancel execution: %w", err)
	}
	if ct.RowsAffected() > 0 {
		return true, nil
	}
	const existsQ = `SELECT 1 FROM workflow_executions
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	var one int
	err = s.querier(ctx).QueryRow(ctx, existsQ+visible, args...).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.cancel_exists_failed", "workflow.repository.WorkflowStore.CancelExecution", "query", err)
		return false, fmt.Errorf("cancel execution exists-check: %w", err)
	}
	return false, nil
}

// maxCountedExecutions bounds the run count of a list page. Counting walks
// every matching run, so past this many the list reports this many (the pager
// cannot reach further by offset anyway) and keyset paging takes over.
const maxCountedExecutions = 10000

// ListExecutions returns one page of the scope's run history, most recent
// first, with the number of runs matching the filter (up to
// maxCountedExecutions). Every filter is applied in SQL before paging, and
// runs of private workflows the caller cannot see are left out (the same rule
// as the workflow list). A page asked for by position (f.After) skips the
// count. Every full page carries the position of its last run.
func (s *WorkflowStore) ListExecutions(ctx context.Context, f wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	_, size, offset := listPage(f.Page, f.Size, 20)

	where := ` WHERE e.tenant_id = $1 AND e.company_id = $2 AND e.deleted_at IS NULL`
	args := []any{scope.TenantID, scope.CompanyID}
	filter := func(condition string, value any) {
		args = append(args, value)
		where += fmt.Sprintf(condition, len(args))
	}
	if workflowID := strings.TrimSpace(f.WorkflowID); workflowID != "" {
		filter(` AND e.workflow_id = $%d`, workflowID)
	}
	if entityType := strings.TrimSpace(f.EntityType); entityType != "" {
		filter(` AND e.entity_type = $%d`, entityType)
		if entityID := strings.TrimSpace(f.EntityID); entityID != "" {
			filter(` AND e.entity_id = $%d`, entityID)
		}
	}
	if f.Status != "" {
		filter(` AND e.status = $%d`, f.Status)
	}
	if trigger := strings.TrimSpace(f.Trigger); trigger != "" {
		filter(` AND workflows.trigger = $%d`, trigger)
	}
	switch {
	case f.Mode != "":
		filter(` AND e.mode = $%d`, f.Mode)
	case !f.IncludeTest:
		filter(` AND e.mode <> $%d`, wftypes.ExecutionModeTest)
	}
	visibility, visibilityArgs := privateVisibilityClause(ctx, len(args)+1)
	where += visibility
	args = append(args, visibilityArgs...)

	page := wftypes.ExecutionPage{Total: -1}
	if f.After == nil {
		// Without a visibility rule the join cannot drop a run (every run's
		// workflow exists), so the count reads runs only.
		from := `workflow_executions e`
		if visibility != "" || strings.TrimSpace(f.Trigger) != "" {
			from += ` JOIN workflows ON workflows.id = e.workflow_id`
		}
		countQ := pgkit.FormatSQL(`SELECT COUNT(*) FROM (SELECT 1 FROM %s%s LIMIT %s) counted`,
			pgkit.LiteralSQL(from), pgkit.LiteralSQL(where), pgkit.LiteralSQL(strconv.Itoa(maxCountedExecutions))).SQL()
		if err := s.querier(ctx).QueryRow(ctx, countQ, args...).Scan(&page.Total); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.count_failed", "workflow.repository.WorkflowStore.ListExecutions", "query", err)
			return page, fmt.Errorf("count executions: %w", err)
		}
	} else {
		filter(` AND (e.created_at, e.id) < ($%d`, f.After.CreatedAt)
		filter(`, $%d)`, f.After.ID)
		offset = 0
	}

	listQ := `SELECT ` + executionListCols + executionFrom + where +
		fmt.Sprintf(` ORDER BY e.created_at DESC, e.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	rows, err := s.querier(ctx).Query(ctx, listQ, append(args, size, offset)...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.list_failed", "workflow.repository.WorkflowStore.ListExecutions", "query", err)
		return page, fmt.Errorf("list executions: %w", err)
	}
	defer rows.Close()

	page.Executions = []wftypes.WorkflowExecution{}
	for rows.Next() {
		e, err := scanExecution(ctx, rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.listexecutions_failed", "workflow.repository.WorkflowStore.ListExecutions", "scan", err)
			return page, err
		}
		page.Executions = append(page.Executions, *e)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.listexecutions.rows_err", "workflow.repository.WorkflowStore.ListExecutions", "rows_err", err)
		return page, err
	}
	if n := len(page.Executions); n == size {
		last := page.Executions[n-1]
		page.Next = &wftypes.ExecutionPosition{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

// GetExecution fetches a single execution by id, scoped. A run of a private
// workflow the caller cannot see is reported as not found.
func (s *WorkflowStore) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	visibility, visibilityArgs := privateVisibilityClause(ctx, 4)
	return s.getExecution(ctx, id, visibility, visibilityArgs)
}

// GetReservedExecution reads the row an idempotent start reserved. The reader
// is the run itself, not a user, so workflow visibility does not apply.
func (s *WorkflowStore) GetReservedExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	return s.getExecution(ctx, id, "", nil)
}

func (s *WorkflowStore) getExecution(ctx context.Context, id, visibility string, visibilityArgs []any) (*wftypes.WorkflowExecution, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + executionCols + executionFrom + `
		WHERE e.id = $1 AND e.tenant_id = $2 AND e.company_id = $3 AND e.deleted_at IS NULL` + visibility
	args := append([]any{id, scope.TenantID, scope.CompanyID}, visibilityArgs...)
	e, err := scanExecution(ctx, s.querier(ctx).QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.get_failed", "workflow.repository.WorkflowStore.GetExecution", "query", err)
		return nil, fmt.Errorf("get execution: %w", err)
	}
	return e, nil
}
