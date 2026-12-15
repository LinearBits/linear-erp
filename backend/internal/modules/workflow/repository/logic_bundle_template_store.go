package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *LogicStore) ListLogicBundleTemplates(ctx context.Context, logicKey string) ([]LogicBundleTemplateRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	q := `SELECT id, logic_key, COALESCE(name,''), COALESCE(description,''), COALESCE(tags,'[]'::jsonb),
		content, COALESCE(created_by_id,''), created_at, updated_at
		FROM logic_bundle_templates
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`
	args := []any{scope.TenantID, scope.CompanyID}
	if logicKey != "" {
		q += ` AND logic_key = $3`
		args = append(args, logicKey)
	}
	q += ` ORDER BY updated_at DESC, id`
	// A company's own saved rule templates: each row carries its whole
	// content, so the list is bounded.
	const maxSavedLogicTemplates = 500
	return pagination.ScanCapped(maxSavedLogicTemplates, func(limit, offset int32) ([]LogicBundleTemplateRecord, error) {
		paged, pageArgs := pagination.AppendLimitOffset(q, args, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, pageArgs...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_bundle.listlogicbundletemplates_failed", "workflow.repository.LogicStore.ListLogicBundleTemplates", "exec", err)
			return nil, err
		}
		defer rows.Close()
		var out []LogicBundleTemplateRecord
		for rows.Next() {
			rec, err := scanLogicBundleTemplate(rows)
			if err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.logic_bundle.listlogicbundletemplates_failed", "workflow.repository.LogicStore.ListLogicBundleTemplates", "scan", err)
				return nil, err
			}
			out = append(out, *rec)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_bundle.listlogicbundletemplates.rows_err", "workflow.repository.LogicStore.ListLogicBundleTemplates", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

func (s *LogicStore) GetLogicBundleTemplate(ctx context.Context, id string) (*LogicBundleTemplateRecord, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, logic_key, COALESCE(name,''), COALESCE(description,''), COALESCE(tags,'[]'::jsonb),
		content, COALESCE(created_by_id,''), created_at, updated_at
		FROM logic_bundle_templates
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
	rec, err := scanLogicBundleTemplate(s.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return rec, err
}

func (s *LogicStore) CreateLogicBundleTemplate(ctx context.Context, rec *LogicBundleTemplateRecord) error {
	scope := tenant.FromContext(ctx)
	tags, err := json.Marshal(rec.Tags)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_bundle.createlogicbundletemplate_failed", "workflow.repository.LogicStore.CreateLogicBundleTemplate", "marshal", err)
		return err
	}
	const q = `INSERT INTO logic_bundle_templates
		(id, tenant_id, company_id, logic_key, name, description, tags, content, created_by_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	_, err = s.querier(ctx).Exec(ctx, q,
		rec.ID, scope.TenantID, scope.CompanyID, rec.LogicKey, rec.Name, nullable(rec.Description),
		tags, rec.Content, nullable(rec.CreatedByID), rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_bundle.createlogicbundletemplate_failed", "workflow.repository.LogicStore.CreateLogicBundleTemplate", "exec", err)
	}
	return err
}

func scanLogicBundleTemplate(row rowScanner) (*LogicBundleTemplateRecord, error) {
	var rec LogicBundleTemplateRecord
	var tags []byte
	if err := row.Scan(
		&rec.ID, &rec.LogicKey, &rec.Name, &rec.Description, &tags,
		&rec.Content, &rec.CreatedByID, &rec.CreatedAt, &rec.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(tags) > 0 {
		if err := json.Unmarshal(tags, &rec.Tags); err != nil {
			return nil, fmt.Errorf("bundle template %s tags: %w", rec.ID, err)
		}
	}
	return &rec, nil
}
