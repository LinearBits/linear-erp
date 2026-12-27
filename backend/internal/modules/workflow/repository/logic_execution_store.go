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

// logicExecutionColumns are the columns of a run in the order they are written
// and read.
const logicExecutionColumns = `id, logic_key, workflow_id, decision_table_id, status,
	input, output, error, trace, duration_ms, created_at, entity_type, entity_id`

const logicExecutionColumnCount = 13

func logicExecutionValues(ex *LogicExecution) []any {
	return []any{
		ex.ID, ex.LogicKey, nullable(ex.WorkflowID), nullable(ex.DecisionTableID), ex.Status,
		ex.Input, nullableJSON(ex.Output), nullable(ex.Error), nullableJSON(ex.Trace), ex.DurationMs, ex.CreatedAt,
		nullable(ex.EntityType), nullable(ex.EntityID),
	}
}

// CreateLogicExecution keeps one run of a rule.
func (s *LogicStore) CreateLogicExecution(ctx context.Context, ex *LogicExecution) error {
	return s.CreateLogicExecutionsBatch(ctx, []*LogicExecution{ex})
}

// CreateLogicExecutionsBatch inserts multiple logic_executions rows belonging
// to the context's tenant/company scope in a single multi-row SQL statement.
func (s *LogicStore) CreateLogicExecutionsBatch(ctx context.Context, executions []*LogicExecution) error {
	if len(executions) == 0 {
		return nil
	}
	scope := tenant.FromContext(ctx)
	var b strings.Builder
	b.WriteString(`INSERT INTO logic_executions (tenant_id, company_id, ` + logicExecutionColumns + `) VALUES `)
	args := make([]any, 0, 2+len(executions)*logicExecutionColumnCount)
	args = append(args, scope.TenantID, scope.CompanyID)
	for i, ex := range executions {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("($1,$2")
		for _, value := range logicExecutionValues(ex) {
			args = append(args, value)
			fmt.Fprintf(&b, ",$%d", len(args))
		}
		b.WriteByte(')')
	}
	if _, err := s.querier(ctx).Exec(ctx, b.String(), args...); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.insert_logic_execution_batch_failed", "workflow.repository.LogicStore.CreateLogicExecutionsBatch", "exec", err)
		return fmt.Errorf("insert logic executions batch (%d rows): %w", len(executions), err)
	}
	return nil
}

func scanLogicExecution(row rowScanner) (*LogicExecution, error) {
	var ex LogicExecution
	var workflowID, tableID, errText, entityType, entityID *string
	if err := row.Scan(
		&ex.ID, &ex.LogicKey, &workflowID, &tableID, &ex.Status,
		&ex.Input, &ex.Output, &errText, &ex.Trace, &ex.DurationMs, &ex.CreatedAt,
		&entityType, &entityID,
	); err != nil {
		return nil, err
	}
	ex.WorkflowID, ex.DecisionTableID, ex.Error = said(workflowID), said(tableID), said(errText)
	ex.EntityType, ex.EntityID = said(entityType), said(entityID)
	return &ex, nil
}

func said(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// ListLogicExecutions returns recent executions for a logic key (newest first).
func (s *LogicStore) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]LogicExecution, error) {
	return s.listLogicExecutions(ctx, "logic_key = $4", limit, logicKey)
}

// ListRecordDecisions returns the recent decisions about one record, whichever
// rule made them (newest first).
func (s *LogicStore) ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) ([]LogicExecution, error) {
	return s.listLogicExecutions(ctx, "entity_type = $4 AND entity_id = $5", limit, entityType, entityID)
}

func (s *LogicStore) listLogicExecutions(ctx context.Context, where string, limit int, args ...any) ([]LogicExecution, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	scope := tenant.FromContext(ctx)
	q := "SELECT " + logicExecutionColumns + " FROM logic_executions" +
		" WHERE tenant_id = $1 AND company_id = $2 AND " + where +
		" ORDER BY created_at DESC LIMIT $3"
	rows, err := s.querier(ctx).Query(ctx, q, append([]any{scope.TenantID, scope.CompanyID, limit}, args...)...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.list_logic_executions_failed", "workflow.repository.LogicStore.listLogicExecutions", "query", err)
		return nil, fmt.Errorf("list logic executions: %w", err)
	}
	defer rows.Close()
	var out []LogicExecution
	for rows.Next() {
		ex, err := scanLogicExecution(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.listlogicexecutions_failed", "workflow.repository.LogicStore.listLogicExecutions", "scan", err)
			return nil, err
		}
		out = append(out, *ex)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_execution.listlogicexecutions.rows_err", "workflow.repository.LogicStore.listLogicExecutions", "rows_err", err)
		return out, err
	}
	return out, nil
}

// GetLogicExecution returns one execution by id in the current scope.
func (s *LogicStore) GetLogicExecution(ctx context.Context, id string) (*LogicExecution, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = "SELECT " + logicExecutionColumns + " FROM logic_executions WHERE id = $1 AND tenant_id = $2 AND company_id = $3"
	ex, err := scanLogicExecution(s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return ex, err
}
