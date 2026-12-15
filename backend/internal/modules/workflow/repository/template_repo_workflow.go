package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

func scanPlatformWorkflowTemplate(row rowScanner) (*types.PlatformWorkflowTemplate, error) {
	var t types.PlatformWorkflowTemplate
	var tags, data []byte
	if err := row.Scan(
		&t.ID, &t.TemplateKey, &t.Name, &t.Description, &t.Icon, &tags,
		&t.Trigger, &t.Category, &data, &t.Version, &t.Status, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(tags, &t.Tags); err != nil {
		t.Tags = nil
	}
	t.Data = data
	return &t, nil
}

func (s *TemplateStore) ListPlatformWorkflowTemplates(ctx context.Context) ([]types.PlatformWorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, template_key, name, COALESCE(description,''), COALESCE(icon,''), tags,
		COALESCE(trigger,''), COALESCE(category,''), data, version, status, created_at, updated_at
		FROM platform_workflow_templates WHERE deleted_at IS NULL ORDER BY name, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.PlatformWorkflowTemplate, error) {
		paged, args := pagination.AppendLimitOffset(q, nil, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.list_platform_workflow_templates_failed", "workflow.repository.TemplateStore.ListPlatformWorkflowTemplates", "query", err)
			return nil, fmt.Errorf("list platform workflow templates: %w", err)
		}
		defer rows.Close()
		var out []types.PlatformWorkflowTemplate
		for rows.Next() {
			t, err := scanPlatformWorkflowTemplate(rows)
			if err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.template.listplatformworkflowtemplates_failed", "workflow.repository.TemplateStore.ListPlatformWorkflowTemplates", "scan", err)
				return nil, err
			}
			out = append(out, *t)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.listplatformworkflowtemplates.rows_err", "workflow.repository.TemplateStore.ListPlatformWorkflowTemplates", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

// platformWorkflowTemplateID checks the id a platform workflow template is
// addressed by. The seeded starters carry readable ids ("plt-wf-<key>") and
// templates created through the API carry UUIDs, so any non-blank id is valid;
// one that names no row is not found.
func platformWorkflowTemplateID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", apperr.BadRequest("id is required")
	}
	return id, nil
}

func (s *TemplateStore) GetPlatformWorkflowTemplate(ctx context.Context, id string) (*types.PlatformWorkflowTemplate, error) {
	id, err := platformWorkflowTemplateID(id)
	if err != nil {
		return nil, err
	}
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, template_key, name, COALESCE(description,''), COALESCE(icon,''), tags,
		COALESCE(trigger,''), COALESCE(category,''), data, version, status, created_at, updated_at
		FROM platform_workflow_templates WHERE id = $1 AND deleted_at IS NULL`
	t, err := scanPlatformWorkflowTemplate(s.querier(ctx).QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) GetPlatformWorkflowTemplateByKey(ctx context.Context, templateKey string) (*types.PlatformWorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, template_key, name, COALESCE(description,''), COALESCE(icon,''), tags,
		COALESCE(trigger,''), COALESCE(category,''), data, version, status, created_at, updated_at
		FROM platform_workflow_templates WHERE template_key = $1 AND deleted_at IS NULL`
	t, err := scanPlatformWorkflowTemplate(s.querier(ctx).QueryRow(ctx, q, templateKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) UpsertPlatformWorkflowTemplate(ctx context.Context, t *types.PlatformWorkflowTemplate) error {
	tags, _ := json.Marshal(t.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	const q = `INSERT INTO platform_workflow_templates
		(id, template_key, name, description, icon, tags, trigger, category, data, version, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (template_key) DO UPDATE SET
			name = EXCLUDED.name, description = EXCLUDED.description, icon = EXCLUDED.icon,
			tags = EXCLUDED.tags, trigger = EXCLUDED.trigger, category = EXCLUDED.category,
			data = EXCLUDED.data, version = EXCLUDED.version, status = EXCLUDED.status,
			updated_at = EXCLUDED.updated_at, deleted_at = NULL
		RETURNING id`
	var returnedID string
	if err := s.querier(ctx).QueryRow(ctx, q,
		t.ID, t.TemplateKey, t.Name, nullable(t.Description), nullable(t.Icon), tags,
		nullable(t.Trigger), nullable(t.Category), bytesOrEmpty(t.Data),
		t.Version, t.Status, t.CreatedAt, t.UpdatedAt,
	).Scan(&returnedID); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_upsert_platform_workflow_template_failed", "workflow.repository.TemplateStore.UpsertPlatformWorkflowTemplate", "exec", err)
		return apperr.Wrap("workflow upsert platform workflow template", err)
	}
	t.ID = returnedID
	return nil
}

func (s *TemplateStore) DeletePlatformWorkflowTemplate(ctx context.Context, id string) error {
	id, err := platformWorkflowTemplateID(id)
	if err != nil {
		return err
	}
	const q = `UPDATE platform_workflow_templates SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, id)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_delete_platform_workflow_template_failed", "workflow.repository.TemplateStore.DeletePlatformWorkflowTemplate", "exec", err)
		return apperr.Wrap("workflow delete platform workflow template", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}
