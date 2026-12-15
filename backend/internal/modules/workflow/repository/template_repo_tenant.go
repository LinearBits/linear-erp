package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func scanTenantLogicTemplate(row rowScanner) (*types.TenantLogicTemplate, error) {
	var t types.TenantLogicTemplate
	var tags, tableContent, graphData, inputSchema, outputSchema []byte
	var variantKey, sourcePlatformID *string
	var sourcePlatformVersion *int
	if err := row.Scan(
		&t.ID, &t.TenantID, &t.LogicKey, &variantKey, &t.Name, &t.Description, &tags,
		&t.Representation, &tableContent, &graphData, &inputSchema, &outputSchema,
		&sourcePlatformID, &sourcePlatformVersion,
		&t.Version, &t.Status, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if variantKey != nil {
		t.VariantKey = *variantKey
	}
	if sourcePlatformID != nil {
		t.SourcePlatformTemplateID = *sourcePlatformID
	}
	if sourcePlatformVersion != nil {
		t.SourcePlatformVersion = *sourcePlatformVersion
	}
	if err := json.Unmarshal(tags, &t.Tags); err != nil {
		t.Tags = nil
	}
	t.TableContent = tableContent
	t.GraphData = graphData
	t.InputSchema = inputSchema
	t.OutputSchema = outputSchema
	return &t, nil
}

func (s *TemplateStore) GetTenantLogicTemplateByKey(ctx context.Context, tenantID, logicKey, variantKey string) (*types.TenantLogicTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, tenant_id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		source_platform_template_id, source_platform_version,
		version, status, created_at, updated_at
		FROM tenant_logic_templates
		WHERE tenant_id = $1 AND logic_key = $2 AND (($3 = '' AND variant_key IS NULL) OR variant_key = $3)
		  AND deleted_at IS NULL LIMIT 1`
	t, err := scanTenantLogicTemplate(s.querier(ctx).QueryRow(ctx, q, tenantID, logicKey, variantKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) ListTenantLogicTemplates(ctx context.Context, tenantID string) ([]types.TenantLogicTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, tenant_id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		source_platform_template_id, source_platform_version,
		version, status, created_at, updated_at
		FROM tenant_logic_templates WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY logic_key, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.TenantLogicTemplate, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{tenantID}, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.list_tenant_logic_templates_failed", "workflow.repository.TemplateStore.ListTenantLogicTemplates", "query", err)
			return nil, fmt.Errorf("list tenant logic templates: %w", err)
		}
		defer rows.Close()
		var out []types.TenantLogicTemplate
		for rows.Next() {
			t, err := scanTenantLogicTemplate(rows)
			if err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.template.listtenantlogictemplates_failed", "workflow.repository.TemplateStore.ListTenantLogicTemplates", "scan", err)
				return nil, err
			}
			out = append(out, *t)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.listtenantlogictemplates.rows_err", "workflow.repository.TemplateStore.ListTenantLogicTemplates", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

func (s *TemplateStore) UpsertTenantLogicTemplate(ctx context.Context, t *types.TenantLogicTemplate) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	tags, _ := json.Marshal(t.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	var variantKey *string
	if t.VariantKey != "" {
		variantKey = &t.VariantKey
	}
	var sourceID *string
	if t.SourcePlatformTemplateID != "" {
		sourceID = &t.SourcePlatformTemplateID
	}
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	const q = `INSERT INTO tenant_logic_templates
		(id, tenant_id, logic_key, variant_key, name, description, tags, representation,
		 table_content, graph_data, input_schema, output_schema,
		 source_platform_template_id, source_platform_version, version, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (tenant_id, logic_key, variant_key) DO UPDATE SET
			name = EXCLUDED.name, description = EXCLUDED.description, tags = EXCLUDED.tags,
			representation = EXCLUDED.representation, table_content = EXCLUDED.table_content,
			graph_data = EXCLUDED.graph_data, input_schema = EXCLUDED.input_schema,
			output_schema = EXCLUDED.output_schema, source_platform_template_id = EXCLUDED.source_platform_template_id,
			source_platform_version = EXCLUDED.source_platform_version, version = EXCLUDED.version,
			status = EXCLUDED.status, updated_at = EXCLUDED.updated_at, deleted_at = NULL
		RETURNING id, created_at`
	// The key treats a NULL variant as a value (NULLS NOT DISTINCT), so
	// re-forking the default updates the existing row; report its identity.
	err := s.querier(ctx).QueryRow(ctx, q,
		t.ID, t.TenantID, t.LogicKey, variantKey, t.Name, nullable(t.Description), tags, t.Representation,
		bytesOrEmpty(t.TableContent), bytesOrEmpty(t.GraphData),
		nullableJSON(t.InputSchema), nullableJSON(t.OutputSchema),
		sourceID, nullableInt(t.SourcePlatformVersion), t.Version, t.Status, t.CreatedAt, t.UpdatedAt,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_upsert_tenant_logic_template_failed", "workflow.repository.TemplateStore.UpsertTenantLogicTemplate", "exec", err)
		return apperr.Wrap("workflow upsert tenant logic template", err)
	}
	return nil
}

// DeleteTenantLogicTemplateByKey removes the tenant's own default of a rule
// (the row without a variant), so its companies inherit the platform default
// again. It reports NotFound when the tenant has none. The row is kept,
// marked deleted: pinning the rule again revives it.
func (s *TemplateStore) DeleteTenantLogicTemplateByKey(ctx context.Context, tenantID, logicKey string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	const q = `UPDATE tenant_logic_templates SET deleted_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND logic_key = $2 AND variant_key IS NULL AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, tenantID, logicKey)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.delete_tenant_logic_template_failed", "workflow.repository.TemplateStore.DeleteTenantLogicTemplateByKey", "exec", err)
		return apperr.Wrap("workflow delete tenant logic template", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func scanTenantWorkflowTemplate(row rowScanner) (*types.TenantWorkflowTemplate, error) {
	var t types.TenantWorkflowTemplate
	var tags, data []byte
	var sourcePlatformID *string
	var sourcePlatformVersion *int
	if err := row.Scan(
		&t.ID, &t.TenantID, &t.TemplateKey, &t.Name, &t.Description, &t.Icon, &tags,
		&t.Trigger, &t.Category, &data, &sourcePlatformID, &sourcePlatformVersion,
		&t.Version, &t.Status, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if sourcePlatformID != nil {
		t.SourcePlatformTemplateID = *sourcePlatformID
	}
	if sourcePlatformVersion != nil {
		t.SourcePlatformVersion = *sourcePlatformVersion
	}
	if err := json.Unmarshal(tags, &t.Tags); err != nil {
		t.Tags = nil
	}
	t.Data = data
	return &t, nil
}

func (s *TemplateStore) GetTenantWorkflowTemplateByKey(ctx context.Context, tenantID, templateKey string) (*types.TenantWorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, tenant_id, template_key, name, COALESCE(description,''), COALESCE(icon,''), tags,
		COALESCE(trigger,''), COALESCE(category,''), data,
		source_platform_template_id, source_platform_version,
		version, status, created_at, updated_at
		FROM tenant_workflow_templates WHERE tenant_id = $1 AND template_key = $2 AND deleted_at IS NULL`
	t, err := scanTenantWorkflowTemplate(s.querier(ctx).QueryRow(ctx, q, tenantID, templateKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) ListTenantWorkflowTemplates(ctx context.Context, tenantID string) ([]types.TenantWorkflowTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, tenant_id, template_key, name, COALESCE(description,''), COALESCE(icon,''), tags,
		COALESCE(trigger,''), COALESCE(category,''), data,
		source_platform_template_id, source_platform_version,
		version, status, created_at, updated_at
		FROM tenant_workflow_templates WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY name, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.TenantWorkflowTemplate, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{tenantID}, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.list_tenant_workflow_templates_failed", "workflow.repository.TemplateStore.ListTenantWorkflowTemplates", "query", err)
			return nil, fmt.Errorf("list tenant workflow templates: %w", err)
		}
		defer rows.Close()
		var out []types.TenantWorkflowTemplate
		for rows.Next() {
			t, err := scanTenantWorkflowTemplate(rows)
			if err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.template.listtenantworkflowtemplates_failed", "workflow.repository.TemplateStore.ListTenantWorkflowTemplates", "scan", err)
				return nil, err
			}
			out = append(out, *t)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.listtenantworkflowtemplates.rows_err", "workflow.repository.TemplateStore.ListTenantWorkflowTemplates", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

func (s *TemplateStore) UpsertTenantWorkflowTemplate(ctx context.Context, t *types.TenantWorkflowTemplate) error {
	tags, _ := json.Marshal(t.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	var sourceID *string
	if t.SourcePlatformTemplateID != "" {
		sourceID = &t.SourcePlatformTemplateID
	}
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	const q = `INSERT INTO tenant_workflow_templates
		(id, tenant_id, template_key, name, description, icon, tags, trigger, category, data,
		 source_platform_template_id, source_platform_version, version, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (tenant_id, template_key) DO UPDATE SET
			name = EXCLUDED.name, description = EXCLUDED.description, icon = EXCLUDED.icon,
			tags = EXCLUDED.tags, trigger = EXCLUDED.trigger, category = EXCLUDED.category,
			data = EXCLUDED.data, source_platform_template_id = EXCLUDED.source_platform_template_id,
			source_platform_version = EXCLUDED.source_platform_version, version = EXCLUDED.version,
			status = EXCLUDED.status, updated_at = EXCLUDED.updated_at, deleted_at = NULL
		RETURNING id, created_at`
	// Forking a starter the tenant already has updates the existing row;
	// report its identity, as UpsertTenantLogicTemplate does.
	err := s.querier(ctx).QueryRow(ctx, q,
		t.ID, t.TenantID, t.TemplateKey, t.Name, nullable(t.Description), nullable(t.Icon), tags,
		nullable(t.Trigger), nullable(t.Category), bytesOrEmpty(t.Data),
		sourceID, nullableInt(t.SourcePlatformVersion), t.Version, t.Status, t.CreatedAt, t.UpdatedAt,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_upsert_tenant_workflow_template_failed", "workflow.repository.TemplateStore.UpsertTenantWorkflowTemplate", "exec", err)
		return apperr.Wrap("workflow upsert tenant workflow template", err)
	}
	return nil
}

func (s *TemplateStore) DeleteCompanyLogicOverride(ctx context.Context, logicKey string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	scope := tenant.FromContext(ctx)
	tag, err := s.querier(ctx).Exec(ctx,
		`UPDATE decision_tables SET deleted_at = NOW(), updated_at = NOW()
		 WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND deleted_at IS NULL`,
		scope.TenantID, scope.CompanyID, logicKey,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_delete_company_logic_override_decision_table_failed", "workflow.repository.TemplateStore.DeleteCompanyLogicOverride", "exec", err)
		return apperr.Wrap("workflow delete company logic override decision table", err)
	}
	tag2, err := s.querier(ctx).Exec(ctx,
		`UPDATE workflows SET deleted_at = NOW(), updated_at = NOW()
		 WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL`,
		scope.TenantID, scope.CompanyID, logicKey,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_delete_company_logic_override_workflow_failed", "workflow.repository.TemplateStore.DeleteCompanyLogicOverride", "exec", err)
		return apperr.Wrap("workflow delete company logic override workflow", err)
	}
	if tag.RowsAffected() == 0 && tag2.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func (s *TemplateStore) HasCompanyLogicOverride(ctx context.Context, logicKey string) (bool, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	var count int
	err := s.querier(ctx).QueryRow(ctx,
		`SELECT (
			(SELECT COUNT(*) FROM decision_tables WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND deleted_at IS NULL) +
			(SELECT COUNT(*) FROM workflows WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL)
		)`,
		scope.TenantID, scope.CompanyID, logicKey,
	).Scan(&count)
	return count > 0, err
}

func (s *TemplateStore) SetDecisionTableLineage(ctx context.Context, id, sourceTemplateID, templateScope string, version int, customizedAt time.Time) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE decision_tables SET source_template_id = $1, source_template_scope = $2,
		source_template_version = $3, customized_at = $4, updated_at = NOW()
		WHERE id = $5 AND tenant_id = $6 AND company_id = $7 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, nullable(sourceTemplateID), nullable(templateScope), version, customizedAt, id, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_set_decision_table_lineage_failed", "workflow.repository.TemplateStore.SetDecisionTableLineage", "query", err)
		return apperr.Wrap("workflow.set_decision_table_lineage", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func (s *TemplateStore) SetLogicWorkflowLineage(ctx context.Context, workflowID string, prov types.TemplateProvenance, templateKey string) error {
	scope := tenant.FromContext(ctx)
	var platformID, tenantID *string
	if prov.PlatformTemplateID != "" {
		platformID = &prov.PlatformTemplateID
	}
	if prov.TenantTemplateID != "" {
		tenantID = &prov.TenantTemplateID
	}
	const q = `UPDATE workflows SET source_platform_template_id = $1, source_tenant_template_id = $2,
		source_template_version = $3, template_key = $4, updated_at = NOW()
		WHERE id = $5 AND tenant_id = $6 AND company_id = $7 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, platformID, tenantID, prov.SourceVersion, nullable(templateKey), workflowID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_set_logic_workflow_lineage_failed", "workflow.repository.TemplateStore.SetLogicWorkflowLineage", "query", err)
		return apperr.Wrap("workflow.set_logic_workflow_lineage", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

// bytesOrEmpty returns b unchanged, or a JSON empty-object ({}) sentinel when b is nil/empty.
func bytesOrEmpty(b json.RawMessage) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}
