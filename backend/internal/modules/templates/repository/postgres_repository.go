package repository

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// postgresRepository reads templates through the entity CRUD port and keeps
// template_partials with SQL.
type postgresRepository struct {
	db   db.Pool
	repo plugincaps.CRUDPort
}

func NewRepository(db db.Pool, repo plugincaps.CRUDPort) types.Repository {
	return &postgresRepository{db: db, repo: repo}
}

func mapToTemplate(m map[string]any) (*types.Template, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var t types.Template
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *postgresRepository) GetByID(ctx context.Context, id string) (*types.Template, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	m, err := r.repo.Get(ctx, "Template", id)
	if err != nil || m == nil {
		return nil, err
	}
	return mapToTemplate(m)
}

// GetDefault is the company's active default template of the category, or
// nil when it has none.
func (r *postgresRepository) GetDefault(ctx context.Context, tenantID, companyID, category string) (*types.Template, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	items, err := r.repo.ListData(ctx, "Template", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "category": category,
		"is_default": true, "is_active": true,
	}, 1, 0)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return mapToTemplate(items[0])
}

func (r *postgresRepository) ListPartials(ctx context.Context, tenantID, companyID string) ([]templateengine.TemplatePartial, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	const q = `
		SELECT id, tenant_id, company_id, name, content, COALESCE(description, '')
		FROM template_partials
		WHERE tenant_id = $1 AND company_id = $2
		ORDER BY name, id`
	return pagination.ScanCapped(0, func(limit, offset int32) ([]templateengine.TemplatePartial, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{tenantID, companyID}, limit, offset)
		rows, err := r.db.Query(ctx, paged, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var partials []templateengine.TemplatePartial
		for rows.Next() {
			var p templateengine.TemplatePartial
			if err := rows.Scan(&p.ID, &p.TenantID, &p.CompanyID, &p.Name, &p.Content, &p.Description); err != nil {
				return nil, err
			}
			partials = append(partials, p)
		}
		return partials, rows.Err()
	})
}

// UpsertPartial saves a partial by name. A save without a description keeps
// the one the partial has.
func (r *postgresRepository) UpsertPartial(ctx context.Context, partial templateengine.TemplatePartial) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO template_partials (name, content, tenant_id, company_id, description)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		ON CONFLICT (tenant_id, company_id, name)
		DO UPDATE SET content = EXCLUDED.content,
			description = COALESCE(EXCLUDED.description, template_partials.description),
			updated_at = NOW()`,
		partial.Name, partial.Content, partial.TenantID, partial.CompanyID, partial.Description)
	return err
}
