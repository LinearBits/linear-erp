package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *LogicStore) CreateLogicExecution(ctx context.Context, ex *LogicExecution) error {
	const q = `INSERT INTO logic_executions
		(id, tenant_id, company_id, logic_key, workflow_id, decision_table_id,
		 status, input, output, error, trace, duration_ms, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`
	scope := tenant.FromContext(ctx)
	_, err := s.querier(ctx).Exec(ctx, q,
		ex.ID, scope.TenantID, scope.CompanyID, ex.LogicKey,
		nullable(ex.WorkflowID), nullable(ex.DecisionTableID),
		ex.Status, ex.Input, nullableJSON(ex.Output), nullable(ex.Error),
		nullableJSON(ex.Trace), ex.DurationMs, ex.CreatedAt,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.insert_logic_execution_failed", "workflow.repository.LogicStore.CreateLogicExecution", "exec", err)
		return fmt.Errorf("insert logic execution: %w", err)
	}
	return nil
}

// CreateLogicExecutionsBatch inserts multiple logic_executions rows belonging
// to the context's tenant/company scope in a single multi-row SQL statement.
func (s *LogicStore) CreateLogicExecutionsBatch(ctx context.Context, executions []*LogicExecution) error {
	if len(executions) == 0 {
		return nil
	}
	if len(executions) == 1 {
		return s.CreateLogicExecution(ctx, executions[0])
	}
	scope := tenant.FromContext(ctx)
	const cols = 13
	var b strings.Builder
	b.Grow(180 + len(executions)*48)
	b.WriteString(`INSERT INTO logic_executions
		(id, tenant_id, company_id, logic_key, workflow_id, decision_table_id,
		 status, input, output, error, trace, duration_ms, created_at)
		VALUES `)
	args := make([]any, 0, len(executions)*cols)
	for i, ex := range executions {
		if i > 0 {
			b.WriteByte(',')
		}
		base := i * cols
		fmt.Fprintf(&b, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			base+1, base+2, base+3, base+4, base+5, base+6, base+7,
			base+8, base+9, base+10, base+11, base+12, base+13)
		args = append(args,
			ex.ID, scope.TenantID, scope.CompanyID, ex.LogicKey,
			nullable(ex.WorkflowID), nullable(ex.DecisionTableID),
			ex.Status, ex.Input, nullableJSON(ex.Output), nullable(ex.Error),
			nullableJSON(ex.Trace), ex.DurationMs, ex.CreatedAt,
		)
	}
	if _, err := s.querier(ctx).Exec(ctx, b.String(), args...); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.insert_logic_execution_batch_failed", "workflow.repository.LogicStore.CreateLogicExecutionsBatch", "exec", err)
		return fmt.Errorf("insert logic executions batch (%d rows): %w", len(executions), err)
	}
	return nil
}

func scanLogicExecution(row rowScanner) (*LogicExecution, error) {
	var ex LogicExecution
	var workflowID, tableID, errText *string
	if err := row.Scan(
		&ex.ID, &ex.LogicKey, &workflowID, &tableID,
		&ex.Status, &ex.Input, &ex.Output, &errText, &ex.Trace,
		&ex.DurationMs, &ex.CreatedAt,
	); err != nil {
		return nil, err
	}
	if workflowID != nil {
		ex.WorkflowID = *workflowID
	}
	if tableID != nil {
		ex.DecisionTableID = *tableID
	}
	if errText != nil {
		ex.Error = *errText
	}
	return &ex, nil
}

// ListLogicExecutions returns recent executions for a logic key (newest first).
func (s *LogicStore) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]LogicExecution, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, logic_key, workflow_id, decision_table_id, status,
		input, output, error, trace, duration_ms, created_at
		FROM logic_executions
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3
		ORDER BY created_at DESC
		LIMIT $4`
	rows, err := s.querier(ctx).Query(ctx, q, scope.TenantID, scope.CompanyID, logicKey, limit)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.list_logic_executions_failed", "workflow.repository.LogicStore.ListLogicExecutions", "query", err)
		return nil, fmt.Errorf("list logic executions: %w", err)
	}
	defer rows.Close()
	var out []LogicExecution
	for rows.Next() {
		ex, err := scanLogicExecution(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.listlogicexecutions_failed", "workflow.repository.LogicStore.ListLogicExecutions", "scan", err)
			return nil, err
		}
		out = append(out, *ex)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.listlogicexecutions.rows_err", "workflow.repository.LogicStore.ListLogicExecutions", "rows_err", err)
		return out, err
	}
	return out, nil
}

// GetLogicExecution returns one execution by id in the current scope.
func (s *LogicStore) GetLogicExecution(ctx context.Context, id string) (*LogicExecution, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, logic_key, workflow_id, decision_table_id, status,
		input, output, error, trace, duration_ms, created_at
		FROM logic_executions
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3`
	ex, err := scanLogicExecution(s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return ex, err
}
