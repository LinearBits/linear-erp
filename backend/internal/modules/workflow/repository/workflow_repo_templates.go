package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ---- templates ----------------------------------------------------------

// ListTemplates returns templates visible to the context scope. Templates may
// be company-scoped; tenant scoping is still enforced. When tag is non-empty,
// only templates whose tags JSONB array contains that tag are returned.
func (s *WorkflowStore) ListTemplates(ctx context.Context, tag string) ([]wftypes.WorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	tag = strings.TrimSpace(tag)
	q := `SELECT id, COALESCE(name,''), COALESCE(description,''), COALESCE(icon,''),
		COALESCE(tags,'[]'), COALESCE(trigger,''), data, created_at, updated_at
		FROM workflow_templates
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`
	args := []any{scope.TenantID, scope.CompanyID}
	if tag != "" {
		q += ` AND tags @> jsonb_build_array($3::text)`
		args = append(args, tag)
	}
	// A company's own saved workflow templates: each row carries its whole
	// graph, so the list is bounded.
	q += ` ORDER BY name ASC, id LIMIT 500`
	rows, err := s.querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.list_failed", "workflow.repository.WorkflowStore.ListTemplates", "query", err)
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()

	var out []wftypes.WorkflowTemplate
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.listtemplates_failed", "workflow.repository.WorkflowStore.ListTemplates", "scan", err)
			return nil, err
		}
		out = append(out, *t)
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.listtemplates.rows_err", "workflow.repository.WorkflowStore.ListTemplates", "rows_err", err)
		return out, err
	}
	return out, nil
}

// GetTemplate fetches a single template by id, scoped to tenant.
func (s *WorkflowStore) GetTemplate(ctx context.Context, id string) (*wftypes.WorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, COALESCE(name,''), COALESCE(description,''), COALESCE(icon,''),
		COALESCE(tags,'[]'), COALESCE(trigger,''), data, created_at, updated_at
		FROM workflow_templates
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	row := s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.get_failed", "workflow.repository.WorkflowStore.GetTemplate", "query", err)
		return nil, fmt.Errorf("get template: %w", err)
	}
	return t, nil
}

// CreateTemplate inserts a template (used by the Go-side seeder). ID,
// timestamps and scope must be set.
func (s *WorkflowStore) CreateTemplate(ctx context.Context, t *wftypes.WorkflowTemplate) error {
	graph, err := json.Marshal(t.Graph())
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.marshal_graph_failed", "workflow.repository.WorkflowStore.CreateTemplate", "marshal", err)
		return fmt.Errorf("marshal template graph: %w", err)
	}
	tags, err := json.Marshal(t.Tags)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.marshal_tags_failed", "workflow.repository.WorkflowStore.CreateTemplate", "marshal", err)
		return fmt.Errorf("marshal template tags: %w", err)
	}
	const q = `INSERT INTO workflow_templates
		(id, tenant_id, company_id, name, description, icon, tags, trigger, data, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	_, err = s.querier(ctx).Exec(ctx, q,
		t.ID, t.TenantID, t.CompanyID, t.Name, nullable(t.Description), nullable(t.Icon),
		tags, nullable(t.Trigger), graph, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.create_failed", "workflow.repository.WorkflowStore.CreateTemplate", "exec", err)
		return fmt.Errorf("create template: %w", err)
	}
	return nil
}

// UpdateTemplate updates a tenant-scoped workflow template.
func (s *WorkflowStore) UpdateTemplate(ctx context.Context, t *wftypes.WorkflowTemplate) error {
	scope := tenant.FromContext(ctx)
	graph, err := json.Marshal(t.Graph())
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.marshal_graph_failed", "workflow.repository.WorkflowStore.UpdateTemplate", "marshal", err)
		return fmt.Errorf("marshal template graph: %w", err)
	}
	tags, err := json.Marshal(t.Tags)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.marshal_tags_failed", "workflow.repository.WorkflowStore.UpdateTemplate", "marshal", err)
		return fmt.Errorf("marshal template tags: %w", err)
	}
	const q = `UPDATE workflow_templates
		SET name = $1, description = $2, icon = $3, tags = $4, trigger = $5, data = $6, updated_at = $7
		WHERE id = $8 AND tenant_id = $9 AND company_id = $10 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q,
		t.Name, nullable(t.Description), nullable(t.Icon), tags, nullable(t.Trigger), graph, t.UpdatedAt,
		t.ID, scope.TenantID, scope.CompanyID,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.update_failed", "workflow.repository.WorkflowStore.UpdateTemplate", "exec", err)
		return fmt.Errorf("update template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

// DeleteTemplate soft-deletes a tenant-scoped workflow template.
func (s *WorkflowStore) DeleteTemplate(ctx context.Context, id string) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_templates SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, id, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.canvas_template.delete_failed", "workflow.repository.WorkflowStore.DeleteTemplate", "exec", err)
		return fmt.Errorf("delete template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}
