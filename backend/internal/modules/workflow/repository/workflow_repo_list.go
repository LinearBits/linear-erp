package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CountWorkflows returns the total number of workflows for the context scope.
func (s *WorkflowStore) CountWorkflows(ctx context.Context) (int, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	vis, visArgs := privateVisibilityClause(ctx, 3)
	q := `SELECT COUNT(*) FROM workflows WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL` + vis
	var count int
	err := s.querier(ctx).QueryRow(ctx, q, append([]any{scope.TenantID, scope.CompanyID}, visArgs...)...).Scan(&count)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.count.query_failed", "workflow.repository.WorkflowStore.CountWorkflows", "query", err)
		return 0, fmt.Errorf("count workflows: %w", err)
	}
	return count, nil
}

// VisibleWorkflowNames resolves the same rows as GetWorkflow without fetching graphs.
func (s *WorkflowStore) VisibleWorkflowNames(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	vis, visArgs := privateVisibilityClause(ctx, 4)
	q := `SELECT id, COALESCE(name,'') FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND id = ANY($3::text[]) AND deleted_at IS NULL` + vis
	rows, err := s.querier(ctx).Query(ctx, q, append([]any{scope.TenantID, scope.CompanyID, ids}, visArgs...)...)
	const event = "workflow.repo.visible_names_failed"
	const location = "workflow.repository.WorkflowStore.VisibleWorkflowNames"
	if err != nil {
		logWorkflowRepoInfra(ctx, event, location, "query", err)
		return nil, fmt.Errorf("list visible workflow names: %w", err)
	}
	defer rows.Close()
	names := make(map[string]string, len(ids))
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			logWorkflowRepoInfra(ctx, event, location, "scan", err)
			return nil, err
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, event, location, "rows_err", err)
		return nil, err
	}
	return names, nil
}

// ListWorkflows returns workflows for the context scope with pagination.
func (s *WorkflowStore) ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	_, size, offset := listPage(page, size, 20)
	return s.listWorkflows(ctx, size, offset, time.Time{}, "")
}

// ListWorkflowsAfter continues in descending update order. An empty ID starts the scan.
func (s *WorkflowStore) ListWorkflowsAfter(ctx context.Context, size int, updatedAt time.Time, id string) ([]wftypes.Workflow, error) {
	_, size, _ = listPage(1, size, 20)
	return s.listWorkflows(ctx, size, 0, updatedAt, id)
}

func (s *WorkflowStore) listWorkflows(ctx context.Context, size, offset int, updatedAt time.Time, id string) ([]wftypes.Workflow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	args := []any{scope.TenantID, scope.CompanyID, size, offset}
	cursor := ""
	if id != "" {
		cursor = " AND (updated_at, id) < ($5, $6)"
		args = append(args, updatedAt, id)
	}
	vis, visArgs := privateVisibilityClause(ctx, len(args)+1)
	q := `SELECT ` + workflowSelectCols + `
		FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL` + cursor + vis + `
		ORDER BY updated_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	rows, err := s.querier(ctx).Query(ctx, q, append(args, visArgs...)...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.list.query_failed", "workflow.repository.WorkflowStore.ListWorkflows", "query", err)
		return nil, fmt.Errorf("list workflows: %w", err)
	}
	defer rows.Close()

	var out []wftypes.Workflow
	for rows.Next() {
		w, err := scanWorkflow(ctx, rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.listworkflows_failed", "workflow.repository.WorkflowStore.ListWorkflows", "scan", err)
			return nil, err
		}
		out = append(out, *w)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.listworkflows.rows_err", "workflow.repository.WorkflowStore.ListWorkflows", "rows_err", err)
		return out, err
	}
	return out, nil
}

// ListAllWorkflowsForTriggerSync returns every non-deleted workflow with tenant/company
// scope populated for startup trigger reconciliation. Callers must use an RLS-bypass
// context (e.g. platform_admin scope).
func (s *WorkflowStore) ListAllWorkflowsForTriggerSync(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	_, size, offset := listPage(page, size, 20)
	const q = `SELECT ` + workflowSelectCols + `, tenant_id::text, company_id
		FROM workflows
		WHERE deleted_at IS NULL
		ORDER BY id
		LIMIT $1 OFFSET $2`
	rows, err := s.querier(ctx).Query(ctx, q, size, offset)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.list_all_trigger_sync.query_failed", "workflow.repository.WorkflowStore.ListAllWorkflowsForTriggerSync", "query", err)
		return nil, fmt.Errorf("list all workflows for trigger sync: %w", err)
	}
	defer rows.Close()

	var out []wftypes.Workflow
	for rows.Next() {
		w, err := scanWorkflowForTriggerSync(ctx, rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.listallworkflowsfortriggersync_failed", "workflow.repository.WorkflowStore.ListAllWorkflowsForTriggerSync", "scan", err)
			return nil, err
		}
		out = append(out, *w)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.listallworkflowsfortriggersync.rows_err", "workflow.repository.WorkflowStore.ListAllWorkflowsForTriggerSync", "rows_err", err)
		return out, err
	}
	return out, nil
}
