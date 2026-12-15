package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Process-run status string values (e.g. "success"/"error" for terminal runs)
// must match the logic_process_runs / logic_executions CHECK constraints. This
// store persists the status carried on each ProcessRunRecord rather than
// deriving it locally.

// processCheckpointKey is the key of the trace column under which the
// engine's progress (skipped nodes, reclaim count, wait context and deadline)
// is stored. The rest of the checkpoint, the graph and tables the run is
// pinned to, never changes after the run is created and is written once, to
// the pinned column. Neither leaves the repository: scans merge both into
// ProcessRunRecord.Checkpoint and list queries drop them in SQL.
const processCheckpointKey = "checkpoint"

// processStatusWaiting is the status of a run parked on a wait step.
const processStatusWaiting = "waiting"

// pinnedCheckpointKeys are the ProcessRunCheckpoint fields stored in the
// pinned column. Every other field is progress, rewritten with each step.
var pinnedCheckpointKeys = map[string]bool{
	"nodes": true, "edges": true, "workflowId": true, "tier": true, "revisionId": true,
	"tables": true, "unavailableTables": true,
}

// logicProcessRunColumns is the row shape scanLogicProcessRun reads.
const logicProcessRunColumns = `id, logic_key, status, COALESCE(idempotency_key,''), input, output, COALESCE(error,''),
	trace, pinned, COALESCE(wait_node_id,''), COALESCE(wait_signal_name,''), step_index, node_outputs,
	created_at, updated_at, completed_at, COALESCE(started_by,'')`

// logicProcessRunListColumns is the same shape without the resume state
// (checkpoint and node outputs), which a list row never shows.
const logicProcessRunListColumns = `id, logic_key, status, COALESCE(idempotency_key,''), input, output, COALESCE(error,''),
	trace - '` + processCheckpointKey + `', NULL::jsonb, COALESCE(wait_node_id,''), COALESCE(wait_signal_name,''), step_index, '{}'::jsonb,
	created_at, updated_at, completed_at, COALESCE(started_by,'')`

func (s *LogicStore) CreateLogicProcessRun(ctx context.Context, run *ProcessRunRecord) error {
	scope := tenant.FromContext(ctx)
	inJSON, err := json.Marshal(run.Input)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.createlogicprocessrun_failed", "workflow.repository.LogicStore.CreateLogicProcessRun", "marshal", err)
		return err
	}
	_, traceJSON, nodeOut, err := marshalLogicProcessState(run)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.createlogicprocessrun_failed", "workflow.repository.LogicStore.CreateLogicProcessRun", "marshal", err)
		return err
	}
	pinned, _, err := splitProcessCheckpoint(run.Checkpoint)
	if err != nil {
		return err
	}
	const q = `INSERT INTO logic_process_runs
		(id, tenant_id, company_id, logic_key, status, idempotency_key, input, trace, pinned, step_index, node_outputs,
		 created_at, updated_at, started_by, wait_deadline)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`
	_, err = s.querier(ctx).Exec(ctx, q,
		run.ID, scope.TenantID, scope.CompanyID, run.LogicKey, run.Status,
		nullable(run.IdempotencyKey), inJSON, traceJSON, pinned, run.StepIndex, nodeOut, run.CreatedAt, run.UpdatedAt,
		nullable(run.StartedBy), processWaitDeadline(run),
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.createlogicprocessrun_failed", "workflow.repository.LogicStore.CreateLogicProcessRun", "exec", err)
	}
	return err
}

func (s *LogicStore) GetLogicProcessRun(ctx context.Context, id string) (*ProcessRunRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT ` + logicProcessRunColumns + `
		FROM logic_process_runs
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3`
	rec, err := scanLogicProcessRun(s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return rec, err
}

// GetLogicProcessRunForUpdate fetches a process run with SELECT … FOR UPDATE so
// that concurrent AdvanceLogicProcessRun calls serialize on the same row.
// Must be called inside an active transaction context.
func (s *LogicStore) GetLogicProcessRunForUpdate(ctx context.Context, id string) (*ProcessRunRecord, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT ` + logicProcessRunColumns + `
		FROM logic_process_runs
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3
		FOR UPDATE`
	rec, err := scanLogicProcessRun(s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return rec, err
}

func (s *LogicStore) FindLogicProcessRunByIdempotency(ctx context.Context, logicKey, idempotencyKey string) (*ProcessRunRecord, error) {
	// A replay must see a run that just won a concurrent insert on the writer.
	if strings.TrimSpace(idempotencyKey) == "" {
		return nil, NotFound()
	}
	scope := tenant.FromContext(ctx)
	const q = `SELECT ` + logicProcessRunColumns + `
		FROM logic_process_runs
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND idempotency_key = $4
		  AND status IN ('pending','running','waiting','success')
		ORDER BY created_at DESC LIMIT 1`
	rec, err := scanLogicProcessRun(s.querier(ctx).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, logicKey, idempotencyKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return rec, err
}

func (s *LogicStore) UpdateLogicProcessRun(ctx context.Context, rec *ProcessRunRecord) error {
	scope := tenant.FromContext(ctx)
	outJSON, traceJSON, nodeOut, err := marshalLogicProcessState(rec)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.updatelogicprocessrun_failed", "workflow.repository.LogicStore.UpdateLogicProcessRun", "marshal_state", err)
		return err
	}
	const q = `UPDATE logic_process_runs SET
		status = $4, output = $5, error = $6, trace = $7, wait_node_id = $8, wait_signal_name = $9,
		step_index = $10, node_outputs = $11, updated_at = $12, completed_at = $13, wait_deadline = $14
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3`
	_, err = s.querier(ctx).Exec(ctx, q,
		rec.ID, scope.TenantID, scope.CompanyID, rec.Status, outJSON, nullable(rec.Error), traceJSON,
		nullable(rec.WaitNodeID), nullable(rec.WaitSignalName), rec.StepIndex, nodeOut,
		rec.UpdatedAt, rec.CompletedAt, processWaitDeadline(rec),
	)
	return err
}

func (s *LogicStore) UpdateClaimedLogicProcessRun(ctx context.Context, rec *ProcessRunRecord, expectedUpdatedAt time.Time) (bool, error) {
	scope := tenant.FromContext(ctx)
	outJSON, traceJSON, nodeOut, err := marshalLogicProcessState(rec)
	if err != nil {
		return false, err
	}
	const q = `UPDATE logic_process_runs SET
		status = $4, output = $5, error = $6, trace = $7, wait_node_id = $8, wait_signal_name = $9,
		step_index = $10, node_outputs = $11, updated_at = $12, completed_at = $13, wait_deadline = $15
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3
		  AND status = 'running' AND updated_at = $14`
	ct, err := s.querier(ctx).Exec(ctx, q,
		rec.ID, scope.TenantID, scope.CompanyID, rec.Status, outJSON, nullable(rec.Error), traceJSON,
		nullable(rec.WaitNodeID), nullable(rec.WaitSignalName), rec.StepIndex, nodeOut,
		rec.UpdatedAt, rec.CompletedAt, expectedUpdatedAt, processWaitDeadline(rec),
	)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() == 1, nil
}

func (s *LogicStore) HeartbeatLogicProcessRun(ctx context.Context, id string, expectedUpdatedAt, nextUpdatedAt time.Time) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE logic_process_runs SET updated_at = $4
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3
		  AND status = 'running' AND updated_at = $5`
	ct, err := s.querier(ctx).Exec(ctx, q, id, scope.TenantID, scope.CompanyID, nextUpdatedAt, expectedUpdatedAt)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() == 1, nil
}

func marshalLogicProcessState(rec *ProcessRunRecord) (output, trace, nodeOutputs []byte, err error) {
	if output, err = json.Marshal(rec.Output); err != nil {
		return nil, nil, nil, fmt.Errorf("marshal process run output: %w", err)
	}
	if trace, err = marshalLogicProcessTrace(rec); err != nil {
		return nil, nil, nil, err
	}
	if nodeOutputs, err = json.Marshal(rec.NodeOutputs); err != nil {
		return nil, nil, nil, fmt.Errorf("marshal process run node outputs: %w", err)
	}
	return output, trace, nodeOutputs, nil
}

// marshalLogicProcessTrace encodes the trace column: the run's visible trace
// with the engine's progress beside it under processCheckpointKey. The pinned
// part of the checkpoint is not in it (splitProcessCheckpoint).
func marshalLogicProcessTrace(rec *ProcessRunRecord) ([]byte, error) {
	_, progress, err := splitProcessCheckpoint(rec.Checkpoint)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]any, len(rec.Trace)+1)
	for k, v := range rec.Trace {
		stored[k] = v
	}
	stored[processCheckpointKey] = progress
	trace, err := json.Marshal(stored)
	if err != nil {
		return nil, fmt.Errorf("marshal process run trace: %w", err)
	}
	return trace, nil
}

// splitProcessCheckpoint splits a checkpoint into what the run is pinned to
// (pinnedCheckpointKeys, the pinned column) and its progress (the trace).
func splitProcessCheckpoint(cp wftypes.ProcessRunCheckpoint) (pinned, progress json.RawMessage, err error) {
	raw, err := json.Marshal(cp)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal process run checkpoint: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, nil, fmt.Errorf("split process run checkpoint: %w", err)
	}
	pinnedFields := make(map[string]json.RawMessage, len(pinnedCheckpointKeys))
	for key, value := range fields {
		if pinnedCheckpointKeys[key] {
			pinnedFields[key] = value
			delete(fields, key)
		}
	}
	if pinned, err = json.Marshal(pinnedFields); err != nil {
		return nil, nil, fmt.Errorf("marshal pinned process graph: %w", err)
	}
	if progress, err = json.Marshal(fields); err != nil {
		return nil, nil, fmt.Errorf("marshal process run progress: %w", err)
	}
	return pinned, progress, nil
}

// processWaitDeadline is the wait_deadline column of a run: the deadline of
// its wait step while it waits, NULL otherwise.
func processWaitDeadline(rec *ProcessRunRecord) *time.Time {
	if rec.Status != processStatusWaiting {
		return nil
	}
	return rec.Checkpoint.WaitDeadline
}

func (s *LogicStore) FailPendingLogicProcessRun(ctx context.Context, id, reason string) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE logic_process_runs
		SET status = 'error', error = $4, updated_at = now(), completed_at = now()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND status = 'pending'`
	_, err := s.querier(ctx).Exec(ctx, q, id, scope.TenantID, scope.CompanyID, reason)
	return err
}

// CheckpointLogicProcessRun persists the step a run just completed and
// refreshes updated_at as a lease heartbeat, but only while the caller still
// owns the run: the row must still be running with the updated_at the caller
// last wrote. It writes what changed, not the whole run: the step index, the
// step's output merged into node_outputs, the step appended to the trace and
// the engine's progress. Returns false when another worker has reclaimed the
// run, so the caller must stop executing nodes.
func (s *LogicStore) CheckpointLogicProcessRun(ctx context.Context, rec *ProcessRunRecord, expectedUpdatedAt time.Time, step wftypes.ProcessRunStep) (bool, error) {
	scope := tenant.FromContext(ctx)
	_, progress, err := splitProcessCheckpoint(rec.Checkpoint)
	if err != nil {
		return false, err
	}
	output, err := json.Marshal(map[string]map[string]any{step.NodeID: step.Outputs})
	if err != nil {
		return false, fmt.Errorf("marshal process run node output: %w", err)
	}
	traceStep, err := json.Marshal([]any{step.Trace})
	if err != nil {
		return false, fmt.Errorf("marshal process run step: %w", err)
	}
	const q = `UPDATE logic_process_runs SET
		step_index = $4,
		node_outputs = node_outputs || $5::jsonb,
		trace = jsonb_set(
			jsonb_set(COALESCE(trace, '{}'::jsonb), '{steps}', COALESCE(trace->'steps', '[]'::jsonb) || $6::jsonb),
			'{` + processCheckpointKey + `}', $7::jsonb),
		updated_at = $8
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3
		  AND status = 'running' AND updated_at = $9`
	ct, err := s.querier(ctx).Exec(ctx, q,
		rec.ID, scope.TenantID, scope.CompanyID, rec.StepIndex, output, traceStep, progress,
		rec.UpdatedAt, expectedUpdatedAt,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.checkpoint_failed", "workflow.repository.LogicStore.CheckpointLogicProcessRun", "exec", err)
		return false, err
	}
	return ct.RowsAffected() == 1, nil
}

// ListLogicProcessRuns lists process runs of the caller's tenant and company,
// newest first. Rows carry no node outputs and no checkpoint.
func (s *LogicStore) ListLogicProcessRuns(ctx context.Context, filter wftypes.ProcessRunFilter) ([]ProcessRunRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	args := []any{scope.TenantID, scope.CompanyID}
	// param appends a bound value and returns its placeholder; only
	// placeholders are ever concatenated into the statement.
	param := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	q := `SELECT ` + logicProcessRunListColumns + `
		FROM logic_process_runs
		WHERE tenant_id = $1 AND company_id = $2`
	if filter.LogicKey != "" {
		q += ` AND logic_key = ` + param(filter.LogicKey)
	}
	if filter.Status != "" {
		q += ` AND status = ` + param(filter.Status)
	}
	if filter.Before != nil {
		q += ` AND (created_at, id) < (` + param(filter.Before.CreatedAt) + `, ` + param(filter.Before.ID) + `)`
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ` + param(filter.Limit)
	rows, err := s.querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listlogicprocessruns_failed", "workflow.repository.LogicStore.ListLogicProcessRuns", "exec", err)
		return nil, err
	}
	defer rows.Close()
	var out []ProcessRunRecord
	for rows.Next() {
		rec, err := scanLogicProcessRun(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listlogicprocessruns_failed", "workflow.repository.LogicStore.ListLogicProcessRuns", "scan", err)
			return nil, err
		}
		out = append(out, *rec)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listlogicprocessruns.rows_err", "workflow.repository.LogicStore.ListLogicProcessRuns", "rows_err", err)
		return nil, err
	}
	return out, nil
}

// ProcessRunScope is a recovery row: a run with the tenant and company it
// belongs to. Only ID, Status, UpdatedAt and StartedBy are populated.
type ProcessRunScope struct {
	ProcessRunRecord
	TenantID  string
	CompanyID string
}

// ListActiveLogicProcessRuns returns the recovery fields for pending/running
// runs from the primary, ordered by ID for stable keyset pagination.
func (s *LogicStore) ListActiveLogicProcessRuns(ctx context.Context, limit int, afterID string) ([]ProcessRunScope, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `SELECT tenant_id, company_id, COALESCE(started_by,''), id, status, updated_at
		FROM logic_process_runs
		WHERE status IN ('pending','running') AND id > $1
		ORDER BY id ASC
		LIMIT $2`
	rows, err := s.querier(ctx).Query(ctx, q, afterID, limit)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listactivelogicprocessruns_failed", "workflow.repository.LogicStore.ListActiveLogicProcessRuns", "exec", err)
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
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.listactivelogicprocessruns.rows_err", "workflow.repository.LogicStore.ListActiveLogicProcessRuns", "rows_err", err)
		return out, err
	}
	return out, nil
}

// ProcessRunRecord is the stored process-run row, the type the runner works on.
type ProcessRunRecord = wftypes.ProcessRunRecord

func scanLogicProcessRun(row rowScanner) (*ProcessRunRecord, error) {
	var rec ProcessRunRecord
	var inJSON, outJSON, traceJSON, pinnedJSON, nodeOutJSON []byte
	if err := row.Scan(
		&rec.ID, &rec.LogicKey, &rec.Status, &rec.IdempotencyKey, &inJSON, &outJSON, &rec.Error,
		&traceJSON, &pinnedJSON, &rec.WaitNodeID, &rec.WaitSignalName, &rec.StepIndex, &nodeOutJSON,
		&rec.CreatedAt, &rec.UpdatedAt, &rec.CompletedAt, &rec.StartedBy,
	); err != nil {
		return nil, err
	}
	ctx := context.Background()
	if err := unmarshalLogicProcessJSON(ctx, rec.ID, "input", inJSON, &rec.Input); err != nil {
		return nil, err
	}
	if err := unmarshalLogicProcessJSON(ctx, rec.ID, "output", outJSON, &rec.Output); err != nil {
		return nil, err
	}
	if err := unmarshalLogicProcessTrace(ctx, &rec, traceJSON, pinnedJSON); err != nil {
		return nil, err
	}
	if err := unmarshalLogicProcessJSON(ctx, rec.ID, "node_outputs", nodeOutJSON, &rec.NodeOutputs); err != nil {
		return nil, err
	}
	if rec.NodeOutputs == nil {
		rec.NodeOutputs = map[string]map[string]any{}
	}
	return &rec, nil
}

// unmarshalLogicProcessTrace splits the stored trace column back into the
// run's visible trace and the engine's progress, and lays the pinned column
// over that progress to rebuild the whole checkpoint.
func unmarshalLogicProcessTrace(ctx context.Context, rec *ProcessRunRecord, raw, pinned []byte) error {
	if err := unmarshalLogicProcessJSON(ctx, rec.ID, "trace", raw, &rec.Trace); err != nil {
		return err
	}
	fields := map[string]any{}
	if stored, ok := rec.Trace[processCheckpointKey].(map[string]any); ok {
		fields = stored
	}
	delete(rec.Trace, processCheckpointKey)
	var pinnedFields map[string]any
	if err := unmarshalLogicProcessJSON(ctx, rec.ID, "pinned", pinned, &pinnedFields); err != nil {
		return err
	}
	for key, value := range pinnedFields {
		fields[key] = value
	}
	if len(fields) == 0 {
		return nil
	}
	checkpointJSON, err := json.Marshal(fields)
	if err != nil {
		return fmt.Errorf("re-encode logic process checkpoint for run %s: %w", rec.ID, err)
	}
	return unmarshalLogicProcessJSON(ctx, rec.ID, "checkpoint", checkpointJSON, &rec.Checkpoint)
}

func unmarshalLogicProcessJSON(ctx context.Context, runID, field string, raw []byte, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_process.corrupt_json",
			"workflow.repository.LogicStore.unmarshal", field, err)
		return fmt.Errorf("corrupt logic process %s JSON for run %s: %w", field, runID, err)
	}
	return nil
}
