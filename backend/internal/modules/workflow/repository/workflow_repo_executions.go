package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ---- executions ---------------------------------------------------------

// runningStatuses is the SQL list of the statuses a run holds while it has an
// owner: every other status is final.
const runningStatuses = `('` + wftypes.StatusSubmitted + `','` + wftypes.StatusExecuting + `')`

// CreateExecution inserts an execution record with its definition snapshot.
// ID, CreatedAt and scope must be set; updated_at, the column a run's liveness
// is judged by, is always stamped by the database clock. It returns
// wftypes.ErrExecutionExists when the id or the idempotency key is already
// taken in the tenant/company.
func (s *WorkflowStore) CreateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	input, err := marshalRunInput(e.Input)
	if err != nil {
		return err
	}
	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `INSERT INTO workflow_executions
		(id, tenant_id, company_id, workflow_id, status, error, mode, retry_of,
		 input_params, deduplication_key, runtime_version, started_at, ended_at, created_at,
		 entity_type, entity_id, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NOW())
		ON CONFLICT DO NOTHING`
		ct, err := tx.Exec(ctx, q,
			e.ID, e.TenantID, e.CompanyID, e.WorkflowID, e.Status, nullable(redact.String(e.Error)), executionMode(e.Mode),
			nullable(e.RetryOf), nullableJSON(input), nullable(e.DeduplicationKey), nullable(e.RuntimeVersion),
			e.StartedAt, e.EndedAt, e.CreatedAt, nullable(strings.TrimSpace(e.EntityType)), executionEntityID(e),
		)
		if err != nil {
			return fmt.Errorf("create execution metadata: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return wftypes.ErrExecutionExists
		}
		return upsertExecutionData(ctx, tx, e, "workflow.repository.WorkflowStore.CreateExecution")
	})
}

// MarkExecutionRunning moves a submitted run to executing, stamps when it
// started and sends its first heartbeat. It reports false when the run is no
// longer waiting to start (cancelled, failed by the stale-run reaper, or
// claimed by another process), in which case the caller must not run it.
func (s *WorkflowStore) MarkExecutionRunning(ctx context.Context, execID string, startedAt time.Time) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_executions
		SET status = $1, started_at = COALESCE(started_at, $2), updated_at = NOW()
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND deleted_at IS NULL AND status = $6`
	ct, err := s.querier(ctx).Exec(ctx, q,
		wftypes.StatusExecuting, startedAt, execID, scope.TenantID, scope.CompanyID, wftypes.StatusSubmitted)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.mark_running_failed", "workflow.repository.WorkflowStore.MarkExecutionRunning", "exec", err)
		return false, fmt.Errorf("mark execution running: %w", err)
	}
	return ct.RowsAffected() == 1, nil
}

// TouchExecution is a running execution's heartbeat: it refreshes updated_at
// so the stale-run reaper leaves the run alone. It reports false when the run
// is no longer submitted or executing, which is how a run learns it was
// cancelled or failed from another process.
func (s *WorkflowStore) TouchExecution(ctx context.Context, execID string) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_executions SET updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
		  AND status IN ` + runningStatuses
	ct, err := s.querier(ctx).Exec(ctx, q, execID, scope.TenantID, scope.CompanyID)
	if err != nil {
		return false, fmt.Errorf("touch execution: %w", err)
	}
	return ct.RowsAffected() == 1, nil
}

// SaveExecutionProgress stores the node results a run has produced so far
// (credentials scrubbed, like every stored node result), so the run can be
// read step by step while it executes. It reports false, and writes nothing,
// when the run is no longer submitted or executing: a run that was cancelled or
// failed from outside keeps what it has until its own final write, and that
// final write is never followed by an older snapshot.
func (s *WorkflowStore) SaveExecutionProgress(ctx context.Context, execID string, nodeExecutions []wftypes.NodeExecution) (bool, error) {
	const location = "workflow.repository.WorkflowStore.SaveExecutionProgress"
	scope := tenant.FromContext(ctx)
	data, err := marshalNodeExecutionsScrubbed(nodeExecutions)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.marshal_nodes_failed", location, "marshal", err)
		return false, fmt.Errorf("marshal node executions: %w", err)
	}
	const q = `UPDATE workflow_execution_data d SET data = $1
		FROM workflow_executions e
		WHERE d.execution_id = e.id AND e.id = $2 AND e.tenant_id = $3 AND e.company_id = $4
		  AND e.deleted_at IS NULL AND e.status IN ` + runningStatuses
	ct, err := s.querier(ctx).Exec(ctx, q, string(data), execID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.save_progress_failed", location, "exec", err)
		return false, fmt.Errorf("store execution progress: %w", err)
	}
	return ct.RowsAffected() == 1, nil
}

// UpdateExecution records how a run ended: status, error, usage, timestamps
// and node results. A run that was already finished from outside (cancelled by
// a user, failed by the stale-run reaper) keeps that status and error but
// still receives the node results it produced. How the run started (mode,
// retry link, input, idempotency key) is fixed at CreateExecution.
//
// On return e holds the outcome the row has after the write (status, error,
// start and end time, idempotency key), which is the one written unless the
// run was finished from outside: what a caller goes on to say about the run
// must be what the record says.
func (s *WorkflowStore) UpdateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return s.finishExecution(ctx, e, false, "workflow.repository.WorkflowStore.UpdateExecution")
}

// ReleaseExecution is UpdateExecution for a run that did not reach an outcome
// of its own (it never started, or shutdown stopped it): the idempotency key
// is released with the same write, so a redelivery of the trigger reclaims the
// row and runs instead of being answered with this record. A run that was
// finished from outside keeps its key along with its status.
func (s *WorkflowStore) ReleaseExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return s.finishExecution(ctx, e, true, "workflow.repository.WorkflowStore.ReleaseExecution")
}

func (s *WorkflowStore) finishExecution(ctx context.Context, e *wftypes.WorkflowExecution, releaseKey bool, location string) error {
	var stored storedOutcome
	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	err := postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `UPDATE workflow_executions
		SET status = CASE WHEN status IN ` + runningStatuses + ` THEN $1 ELSE status END,
		    error = CASE WHEN status IN ` + runningStatuses + ` THEN $2 ELSE error END,
		    usage = $3,
		    started_at = COALESCE(started_at, $4),
		    ended_at = CASE WHEN status IN ` + runningStatuses + ` THEN $5 ELSE COALESCE(ended_at, $5) END,
		    runtime_version = COALESCE($6, runtime_version),
		    deduplication_key = CASE WHEN $7::boolean AND status IN ` + runningStatuses + ` THEN NULL ELSE deduplication_key END,
		    updated_at = NOW()
		WHERE id = $8 AND tenant_id = $9 AND company_id = $10 AND deleted_at IS NULL
		RETURNING status, COALESCE(error,''), started_at, ended_at, COALESCE(deduplication_key,'')`
		err := tx.QueryRow(ctx, q,
			e.Status, nullable(redact.String(e.Error)), e.Usage, e.StartedAt, e.EndedAt,
			nullable(e.RuntimeVersion), releaseKey, e.ID, e.TenantID, e.CompanyID,
		).Scan(&stored.status, &stored.err, &stored.startedAt, &stored.endedAt, &stored.deduplicationKey)
		if errors.Is(err, pgx.ErrNoRows) {
			return NotFound()
		}
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.update_meta_failed", location, "exec", err)
			return fmt.Errorf("update execution metadata: %w", err)
		}
		return upsertExecutionData(ctx, tx, e, location)
	})
	if err != nil {
		return err
	}
	stored.applyTo(e)
	return nil
}

// storedOutcome is how a run's row says the run ended, read back from the
// final write.
type storedOutcome struct {
	status           string
	err              string
	startedAt        *time.Time
	endedAt          *time.Time
	deduplicationKey string
}

func (o storedOutcome) applyTo(e *wftypes.WorkflowExecution) {
	e.Status, e.Error, e.DeduplicationKey = o.status, o.err, o.deduplicationKey
	e.StartedAt, e.EndedAt = o.startedAt, o.endedAt
}

// upsertExecutionData stores a run's node results (credentials scrubbed) and,
// when e carries one, its definition snapshot. A nil definition keeps the
// snapshot already stored.
func upsertExecutionData(ctx context.Context, tx pgx.Tx, e *wftypes.WorkflowExecution, location string) error {
	nodeExecs, err := marshalNodeExecutionsScrubbed(e.NodeExecutions)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.marshal_nodes_failed", location, "marshal", err)
		return fmt.Errorf("marshal node executions: %w", err)
	}
	var definition []byte
	if e.Definition != nil {
		if definition, err = json.Marshal(e.Definition); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.execution.marshal_definition_failed", location, "marshal", err)
			return fmt.Errorf("marshal execution definition: %w", err)
		}
	}
	// workflow_data is jsonb NOT NULL; an explicit NULL bypasses the column
	// default, so a first write without a definition stores an empty object.
	const q = `INSERT INTO workflow_execution_data
		(execution_id, data, workflow_data, workflow_version_id, created_at)
		VALUES ($1, $2, COALESCE($3::jsonb, '{}'::jsonb), $4, $5)
		ON CONFLICT (execution_id) DO UPDATE SET
			data = EXCLUDED.data,
			workflow_data = COALESCE($3::jsonb, workflow_execution_data.workflow_data),
			workflow_version_id = COALESCE(EXCLUDED.workflow_version_id, workflow_execution_data.workflow_version_id)`
	if _, err := tx.Exec(ctx, q, e.ID, string(nodeExecs), nullableJSON(definition), nullable(e.WorkflowVersion), e.CreatedAt); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.execution.upsert_data_failed", location, "exec", err)
		return fmt.Errorf("store execution data: %w", err)
	}
	return nil
}

// executionEntityID is the entity_id stored with a run: only a run about a
// record type names a record.
func executionEntityID(e *wftypes.WorkflowExecution) any {
	if strings.TrimSpace(e.EntityType) == "" {
		return nil
	}
	return nullable(strings.TrimSpace(e.EntityID))
}

// marshalRunInput encodes a run's input for the input_params column; a run
// without input stores NULL.
func marshalRunInput(input *wftypes.RunInput) ([]byte, error) {
	if input == nil {
		return nil, nil
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("marshal run input: %w", err)
	}
	if string(raw) == "{}" {
		return nil, nil
	}
	return raw, nil
}

// marshalNodeExecutionsScrubbed encodes node executions for storage with
// credentials redacted from inputs, outputs, items and error text (apiKey,
// password, Authorization headers, ?api_key= in URLs, ...), so run history
// never persists secrets typed into or returned by nodes.
func marshalNodeExecutionsScrubbed(execs []wftypes.NodeExecution) ([]byte, error) {
	if execs == nil {
		execs = []wftypes.NodeExecution{}
	}
	raw, err := json.Marshal(execs)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic []map[string]any
	if err := dec.Decode(&generic); err != nil {
		// Never store what could not be scrubbed.
		return nil, fmt.Errorf("scrub node executions: %w", err)
	}
	for _, ne := range generic {
		for _, field := range []string{"inputs", "outputs", "items", "error"} {
			if v, ok := ne[field]; ok {
				ne[field] = redact.Value(v)
			}
		}
	}
	return json.Marshal(generic)
}
