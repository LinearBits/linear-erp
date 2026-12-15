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
	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// TemplateStore handles platform/tenant template persistence and lineage updates.
type TemplateStore struct {
	pool db.Pool
}

// NewTemplateStore creates a template persistence store.
func NewTemplateStore(pool db.Pool) *TemplateStore {
	return &TemplateStore{pool: pool}
}

func (s *TemplateStore) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.pool)
}

func scanPlatformLogicTemplate(row rowScanner) (*types.PlatformLogicTemplate, error) {
	var t types.PlatformLogicTemplate
	var tags, tableContent, graphData, inputSchema, outputSchema []byte
	var variantKey *string
	if err := row.Scan(
		&t.ID, &t.LogicKey, &variantKey, &t.Name, &t.Description, &tags,
		&t.Representation, &tableContent, &graphData, &inputSchema, &outputSchema,
		&t.Version, &t.Status, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if variantKey != nil {
		t.VariantKey = *variantKey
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

func (s *TemplateStore) ListPlatformLogicTemplates(ctx context.Context) ([]types.PlatformLogicTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		version, status, created_at, updated_at
		FROM platform_logic_templates WHERE deleted_at IS NULL ORDER BY logic_key, variant_key NULLS FIRST, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.PlatformLogicTemplate, error) {
		paged, args := pagination.AppendLimitOffset(q, nil, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.list_platform_logic_templates_failed", "workflow.repository.TemplateStore.ListPlatformLogicTemplates", "query", err)
			return nil, fmt.Errorf("list platform logic templates: %w", err)
		}
		defer rows.Close()
		var out []types.PlatformLogicTemplate
		for rows.Next() {
			t, err := scanPlatformLogicTemplate(rows)
			if err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.template.listplatformlogictemplates_failed", "workflow.repository.TemplateStore.ListPlatformLogicTemplates", "scan", err)
				return nil, err
			}
			out = append(out, *t)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.template.listplatformlogictemplates.rows_err", "workflow.repository.TemplateStore.ListPlatformLogicTemplates", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

func (s *TemplateStore) GetPlatformLogicTemplate(ctx context.Context, id string) (*types.PlatformLogicTemplate, error) {
	var err error
	id, err = entityid.ValidateParam("id", id)
	if err != nil {
		return nil, err
	}
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		version, status, created_at, updated_at
		FROM platform_logic_templates WHERE id = $1 AND deleted_at IS NULL`
	t, err := scanPlatformLogicTemplate(s.querier(ctx).QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) GetPlatformLogicTemplateByKey(ctx context.Context, logicKey, variantKey string) (*types.PlatformLogicTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		version, status, created_at, updated_at
		FROM platform_logic_templates
		WHERE logic_key = $1 AND (($2 = '' AND variant_key IS NULL) OR variant_key = $2)
		  AND deleted_at IS NULL
		ORDER BY updated_at DESC, id
		LIMIT 1`
	t, err := scanPlatformLogicTemplate(s.querier(ctx).QueryRow(ctx, q, logicKey, variantKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

func (s *TemplateStore) GetPlatformLogicTemplateByVariantKey(ctx context.Context, variantKey string) (*types.PlatformLogicTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	const q = `SELECT id, logic_key, variant_key, name, COALESCE(description,''), tags,
		representation, table_content, graph_data, input_schema, output_schema,
		version, status, created_at, updated_at
		FROM platform_logic_templates
		WHERE variant_key = $1 AND deleted_at IS NULL
		ORDER BY updated_at DESC, id
		LIMIT 1`
	t, err := scanPlatformLogicTemplate(s.querier(ctx).QueryRow(ctx, q, variantKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return t, err
}

// platformLogicTemplateKeyLock serialises writers of one (logic_key, variant)
// for the rest of the transaction. The table's unique key treats NULL variants
// as distinct, so nothing in the schema stops two default templates for the
// same logic key; this lock plus the existence check in the create statement do.
const platformLogicTemplateKeyLock = `SELECT pg_advisory_xact_lock(hashtextextended('platform_logic_templates:' || $1::text || ':' || COALESCE($2::text, ''), 0))`

// CreatePlatformLogicTemplate stores a template for a logic key and variant
// that has no live template yet and reports the stored id in t.ID. A key that
// is already taken is a conflict: callers update the existing template
// instead. A soft-deleted template of the same key is brought back with the
// new content, because its row still owns the unique (logic_key, variant_key).
func (s *TemplateStore) CreatePlatformLogicTemplate(ctx context.Context, t *types.PlatformLogicTemplate) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	tags := templateTagsJSON(t.Tags)
	variantKey := nullable(t.VariantKey)
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	const q = `WITH existing AS (
			SELECT id, deleted_at FROM platform_logic_templates
			WHERE logic_key = $2 AND variant_key IS NOT DISTINCT FROM $3::text
			ORDER BY (deleted_at IS NULL) DESC, updated_at DESC, id
			LIMIT 1
		), revived AS (
			UPDATE platform_logic_templates p SET
				name = $4, description = $5, tags = $6, representation = $7,
				table_content = $8, graph_data = $9, input_schema = $10, output_schema = $11,
				version = $12, status = $13, updated_at = $15, deleted_at = NULL
			FROM existing
			WHERE p.id = existing.id AND existing.deleted_at IS NOT NULL
			RETURNING p.id
		), inserted AS (
			INSERT INTO platform_logic_templates
				(id, logic_key, variant_key, name, description, tags, representation,
				 table_content, graph_data, input_schema, output_schema, version, status, created_at, updated_at)
			SELECT $1, $2, $3::text, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
			WHERE NOT EXISTS (SELECT 1 FROM existing)
			RETURNING id
		)
		SELECT id FROM revived UNION ALL SELECT id FROM inserted`
	err := postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, platformLogicTemplateKeyLock, t.LogicKey, variantKey); err != nil {
			return err
		}
		return tx.QueryRow(ctx, q,
			t.ID, t.LogicKey, variantKey, t.Name, nullable(t.Description), tags, t.Representation,
			bytesOrEmpty(t.TableContent), bytesOrEmpty(t.GraphData),
			nullableJSON(t.InputSchema), nullableJSON(t.OutputSchema),
			t.Version, t.Status, t.CreatedAt, t.UpdatedAt,
		).Scan(&t.ID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict(platformLogicTemplateTaken(t.LogicKey, t.VariantKey))
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_create_platform_logic_template_failed", "workflow.repository.TemplateStore.CreatePlatformLogicTemplate", "exec", err)
		return apperr.Wrap("workflow create platform logic template", err)
	}
	return nil
}

func platformLogicTemplateTaken(logicKey, variantKey string) string {
	if variantKey == "" {
		return fmt.Sprintf("a default platform template for logic key %q already exists; update it instead", logicKey)
	}
	return fmt.Sprintf("the platform template variant %q of logic key %q already exists; update it instead", variantKey, logicKey)
}

// UpdatePlatformLogicTemplate writes the editable members of an existing
// template, addressed by id. The logic key and variant of a template never change.
func (s *TemplateStore) UpdatePlatformLogicTemplate(ctx context.Context, t *types.PlatformLogicTemplate) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	id, err := entityid.ValidateParam("id", t.ID)
	if err != nil {
		return err
	}
	t.UpdatedAt = time.Now()
	const q = `UPDATE platform_logic_templates SET
			name = $2, description = $3, tags = $4, representation = $5,
			table_content = $6, graph_data = $7, input_schema = $8, output_schema = $9,
			version = $10, status = $11, updated_at = $12
		WHERE id = $1 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q,
		id, t.Name, nullable(t.Description), templateTagsJSON(t.Tags), t.Representation,
		bytesOrEmpty(t.TableContent), bytesOrEmpty(t.GraphData),
		nullableJSON(t.InputSchema), nullableJSON(t.OutputSchema),
		t.Version, t.Status, t.UpdatedAt,
	)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_update_platform_logic_template_failed", "workflow.repository.TemplateStore.UpdatePlatformLogicTemplate", "exec", err)
		return apperr.Wrap("workflow update platform logic template", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func templateTagsJSON(tags []string) []byte {
	if tags == nil {
		return []byte("[]")
	}
	raw, err := json.Marshal(tags)
	if err != nil {
		return []byte("[]")
	}
	return raw
}

func (s *TemplateStore) DeletePlatformLogicTemplate(ctx context.Context, id string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	var err error
	id, err = entityid.ValidateParam("id", id)
	if err != nil {
		return err
	}
	const q = `UPDATE platform_logic_templates SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, id)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_delete_platform_logic_template_failed", "workflow.repository.TemplateStore.DeletePlatformLogicTemplate", "exec", err)
		return apperr.Wrap("workflow delete platform logic template", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

// UpsertPlatformLogicTemplate writes the platform's built-in template of a
// logic key (t.VariantKey "") or of one variant: the row is inserted when the
// key has no template, a soft-deleted row of the key is brought back, and a
// live row is updated when its content differs (its version moves on). It
// reports whether anything was written, so writing the same content again is
// a no-op. The row's published revision link and draft status belong to the
// platform operator and are left alone.
func (s *TemplateStore) UpsertPlatformLogicTemplate(ctx context.Context, t *types.PlatformLogicTemplate) (bool, error) {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	variantKey := nullable(t.VariantKey)
	now := time.Now()
	const q = `WITH existing AS (
			SELECT id FROM platform_logic_templates
			WHERE logic_key = $2 AND variant_key IS NOT DISTINCT FROM $3::text
			ORDER BY (deleted_at IS NULL) DESC, updated_at DESC, id
			LIMIT 1
		), updated AS (
			UPDATE platform_logic_templates p SET
				name = $4, description = $5, tags = $6, representation = $7,
				table_content = $8, graph_data = $9, status = $10,
				version = p.version + 1, updated_at = $11, deleted_at = NULL
			FROM existing
			WHERE p.id = existing.id
			  AND (p.deleted_at IS NOT NULL
			       OR (p.name, COALESCE(p.description, ''), p.tags, p.representation, p.table_content, p.graph_data, p.status)
			          IS DISTINCT FROM ($4::text, COALESCE($5::text, ''), $6::jsonb, $7::text, $8::jsonb, $9::jsonb, $10::text))
			RETURNING p.id
		), inserted AS (
			INSERT INTO platform_logic_templates
				(id, logic_key, variant_key, name, description, tags, representation,
				 table_content, graph_data, version, status, created_at, updated_at)
			SELECT $1, $2, $3::text, $4, $5, $6, $7, $8, $9, 1, $10, $11, $11
			WHERE NOT EXISTS (SELECT 1 FROM existing)
			RETURNING id
		)
		SELECT id FROM updated UNION ALL SELECT id FROM inserted`
	written := false
	err := postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, platformLogicTemplateKeyLock, t.LogicKey, variantKey); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, q,
			t.ID, t.LogicKey, variantKey, t.Name, nullable(t.Description), templateTagsJSON(t.Tags), t.Representation,
			bytesOrEmpty(t.TableContent), bytesOrEmpty(t.GraphData), t.Status, now,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(&t.ID); err != nil {
				return err
			}
			written = true
		}
		return rows.Err()
	})
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.template.workflow_upsert_platform_logic_template_failed", "workflow.repository.TemplateStore.UpsertPlatformLogicTemplate", "exec", err)
		return false, apperr.Wrap("workflow upsert platform logic template", err)
	}
	return written, nil
}
