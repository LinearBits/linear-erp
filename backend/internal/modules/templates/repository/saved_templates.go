package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SavedTemplateStore persists private and company-shared form templates in
// erp.saved_templates under tenant RLS.
type SavedTemplateStore struct {
	db db.Pool
}

// NewSavedTemplateStore constructs a SavedTemplateStore backed by pool.
func NewSavedTemplateStore(pool db.Pool) *SavedTemplateStore {
	return &SavedTemplateStore{db: pool}
}

func scanSavedTemplate(row pgx.Row) (types.SavedTemplate, error) {
	var t types.SavedTemplate
	var raw []byte
	err := row.Scan(
		&t.ID, &t.TenantID, &t.CompanyID, &t.SurfaceKey, &t.Title,
		&t.Description, &t.Category, &raw, &t.Visibility, &t.Version,
		&t.CreatedByID, &t.CreatedByName, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return types.SavedTemplate{}, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &t.Payload); err != nil {
			return types.SavedTemplate{}, fmt.Errorf("decode saved template payload: %w", err)
		}
	}
	if t.Payload == nil {
		t.Payload = map[string]any{}
	}
	return t, nil
}

const savedTemplateColumns = `id, tenant_id::text, company_id, surface_key, title, description, category, payload, visibility, version, created_by_id, created_by_name, created_at, updated_at`

// List returns company-shared templates and the caller's own private templates.
func (s *SavedTemplateStore) List(ctx context.Context, scope tenant.Scope, surfaceKey string) ([]types.SavedTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.db)
	q := `SELECT ` + savedTemplateColumns + `
		FROM saved_templates
		WHERE tenant_id = $1::uuid AND company_id = $2
		  AND deleted_at IS NULL
		  AND ($3 = '' OR surface_key = $3)
		  AND (visibility = 'company' OR created_by_id = $4)
		ORDER BY (visibility = 'company') DESC, updated_at DESC, id
		LIMIT 500`
	rows, err := s.db.Query(ctx, q, scope.TenantID, scope.CompanyID, surfaceKey, scope.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.SavedTemplate{}
	for rows.Next() {
		item, err := scanSavedTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Get loads one non-deleted template within tenant and company scope.
func (s *SavedTemplateStore) Get(ctx context.Context, scope tenant.Scope, id string) (*types.SavedTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.db)
	item, err := scanSavedTemplate(s.db.QueryRow(ctx,
		`SELECT `+savedTemplateColumns+`
		FROM saved_templates
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL`,
		id, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Create inserts a new saved template row.
func (s *SavedTemplateStore) Create(ctx context.Context, scope tenant.Scope, authorName string, req types.SaveSavedTemplateRequest) (*types.SavedTemplate, error) {
	id := req.ID
	if id == "" {
		id = uuid.NewString()
	}
	raw, err := json.Marshal(req.Payload)
	if err != nil {
		return nil, fmt.Errorf("encode saved template payload: %w", err)
	}
	item, err := scanSavedTemplate(s.db.QueryRow(ctx, `
		INSERT INTO saved_templates
			(id, tenant_id, company_id, surface_key, title, description, category, payload, visibility, version, created_by_id, created_by_name)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, $9, 1, $10, $11)
		RETURNING `+savedTemplateColumns,
		id, scope.TenantID, scope.CompanyID, req.SurfaceKey, req.Title,
		req.Description, req.Category, string(raw), req.Visibility, scope.UserID, authorName))
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Update modifies an existing saved template row with optimistic version control.
func (s *SavedTemplateStore) Update(ctx context.Context, scope tenant.Scope, id string, expectedVersion *int, req types.SaveSavedTemplateRequest) (*types.SavedTemplate, error) {
	raw, err := json.Marshal(req.Payload)
	if err != nil {
		return nil, fmt.Errorf("encode saved template payload: %w", err)
	}
	var item types.SavedTemplate
	if expectedVersion != nil {
		item, err = scanSavedTemplate(s.db.QueryRow(ctx, `
			UPDATE saved_templates
			SET title = $4, description = $5, category = $6, payload = $7::jsonb,
			    visibility = $8, version = version + 1, updated_at = now()
			WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3
			  AND deleted_at IS NULL AND version = $9
			RETURNING `+savedTemplateColumns,
			id, scope.TenantID, scope.CompanyID, req.Title, req.Description,
			req.Category, string(raw), req.Visibility, *expectedVersion))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.PreconditionFailed("This template was updated by someone else. Reload and try again.")
		}
	} else {
		item, err = scanSavedTemplate(s.db.QueryRow(ctx, `
			UPDATE saved_templates
			SET title = $4, description = $5, category = $6, payload = $7::jsonb,
			    visibility = $8, version = version + 1, updated_at = now()
			WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL
			RETURNING `+savedTemplateColumns,
			id, scope.TenantID, scope.CompanyID, req.Title, req.Description,
			req.Category, string(raw), req.Visibility))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("SavedTemplate", id)
		}
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// SoftDelete marks a saved template deleted.
func (s *SavedTemplateStore) SoftDelete(ctx context.Context, scope tenant.Scope, id string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE saved_templates
		SET deleted_at = now(), updated_at = now(), version = version + 1
		WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL`,
		id, scope.TenantID, scope.CompanyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("SavedTemplate", id)
	}
	return nil
}

// FindBySurfaceAndTitle looks up an active template to keep batch imports idempotent.
func (s *SavedTemplateStore) FindBySurfaceAndTitle(ctx context.Context, scope tenant.Scope, surfaceKey, title, visibility string) (*types.SavedTemplate, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.db)
	item, err := scanSavedTemplate(s.db.QueryRow(ctx, `
		SELECT `+savedTemplateColumns+`
		FROM saved_templates
		WHERE tenant_id = $1::uuid AND company_id = $2 AND surface_key = $3
		  AND lower(title) = lower($4) AND visibility = $5 AND deleted_at IS NULL
		  AND (visibility = 'company' OR created_by_id = $6)
		LIMIT 1`,
		scope.TenantID, scope.CompanyID, surfaceKey, title, visibility, scope.UserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}
