package repository

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const partialEntity = "TemplatePartial"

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
// the one the partial has. Every document that includes the partial changes
// with it, so the save has its audit entry and its event.
func (r *postgresRepository) UpsertPartial(ctx context.Context, partial templateengine.TemplatePartial) error {
	return postgres.WithAudit(ctx, r.db, func(ctx context.Context) (*audit.Entry, error) {
		var before, after map[string]any
		if err := db.Querier(ctx, r.db).QueryRow(ctx, `
			INSERT INTO template_partials (name, content, tenant_id, company_id, description)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''))
			ON CONFLICT (tenant_id, company_id, name)
			DO UPDATE SET content = EXCLUDED.content,
				description = COALESCE(EXCLUDED.description, template_partials.description),
				updated_at = NOW()
			RETURNING row_to_json(template_partials.*),
				(SELECT row_to_json(old.*) FROM template_partials old WHERE old.tenant_id = $3 AND old.company_id = $4 AND old.name = $1)`,
			partial.Name, partial.Content, partial.TenantID, partial.CompanyID, partial.Description).Scan(&after, &before); err != nil {
			return nil, err
		}
		ctx = tenant.WithRowScope(ctx, after)
		id := conv.AsString(after["id"])
		action, err := "create", error(nil)
		if before == nil {
			err = crud.PublishCreated(ctx, partialEntity, id, after)
		} else {
			action, err = "update", crud.PublishUpdated(ctx, partialEntity, id, before, after)
		}
		if err != nil {
			return nil, err
		}
		entry := audit.NewEntry(ctx, partialEntity, id, action)
		entry.EntityName, entry.Changes = partial.Name, audit.Diff(before, after)
		return &entry, nil
	})
}
