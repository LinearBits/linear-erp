// Package repository stores the rows of the files kept with records.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type repo struct {
	postgres.RepoBase
}

// New returns the Postgres repository over pool.
func New(pool db.Pool) types.Repository {
	return &repo{RepoBase: postgres.RepoBase{Pool: pool}}
}

const columns = `id, tenant_id::text, company_id, entity_type, entity_id, kind, storage_key, file_name, content_type,
	size_bytes, sha256, COALESCE(upload_key, ''), COALESCE(uploaded_by_id, ''), created_at,
	removed_at, COALESCE(removed_by_id, ''), COALESCE(removal_reason, '')`

func scan(row pgx.Row) (*types.Attachment, error) {
	var a types.Attachment
	err := row.Scan(&a.ID, &a.TenantID, &a.CompanyID, &a.EntityType, &a.EntityID, &a.Kind, &a.StorageKey, &a.FileName, &a.ContentType,
		&a.SizeBytes, &a.SHA256, &a.UploadKey, &a.UploadedByID, &a.CreatedAt, &a.RemovedAt, &a.RemovedByID, &a.RemovalReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func collect(rows pgx.Rows, err error) ([]types.Attachment, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.Attachment{}
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// Insert counts the record's files under a lock on the record, so uploads at
// the same time cannot pass the limit together.
func (r *repo) Insert(ctx context.Context, a *types.Attachment, limit int) (bool, error) {
	q := r.Querier(ctx)
	if limit > 0 {
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			"record-files|"+a.TenantID+"|"+a.EntityType+"|"+a.EntityID); err != nil {
			return false, err
		}
		var n int
		if err := q.QueryRow(ctx, `SELECT count(*) FROM record_attachments
			WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = $4 AND removed_at IS NULL`,
			a.TenantID, a.CompanyID, a.EntityType, a.EntityID).Scan(&n); err != nil {
			return false, err
		}
		if n >= limit {
			return false, apperr.Conflict("this record already has as many files as it can keep; remove one first")
		}
	}
	err := q.QueryRow(ctx, `INSERT INTO record_attachments
		(id, tenant_id, company_id, entity_type, entity_id, kind, storage_key, file_name, content_type, size_bytes, sha256, upload_key, uploaded_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''), NULLIF($13, ''))
		ON CONFLICT DO NOTHING RETURNING created_at`,
		a.ID, a.TenantID, a.CompanyID, a.EntityType, a.EntityID, a.Kind, a.StorageKey, a.FileName, a.ContentType,
		a.SizeBytes, a.SHA256, a.UploadKey, a.UploadedByID).Scan(&a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *repo) Get(ctx context.Context, tenantID, companyID, id string) (*types.Attachment, error) {
	return scan(r.Querier(ctx).QueryRow(ctx, `SELECT `+columns+` FROM record_attachments
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND removed_at IS NULL`, tenantID, companyID, id))
}

func (r *repo) ByUploadKey(ctx context.Context, tenantID, companyID, key string) (*types.Attachment, error) {
	return scan(r.Querier(ctx).QueryRow(ctx, `SELECT `+columns+` FROM record_attachments
		WHERE tenant_id = $1 AND company_id = $2 AND upload_key = $3`, tenantID, companyID, key))
}

func (r *repo) Issued(ctx context.Context, tenantID, companyID, entityType, entityID string) (*types.Attachment, error) {
	return scan(r.Querier(ctx).QueryRow(ctx, `SELECT `+columns+` FROM record_attachments
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = $4 AND kind = 'issued'`,
		tenantID, companyID, entityType, entityID))
}

func (r *repo) List(ctx context.Context, tenantID, companyID, entityType, entityID string) ([]types.Attachment, error) {
	return collect(r.Querier(ctx).Query(ctx, `SELECT `+columns+` FROM record_attachments
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = $4 AND removed_at IS NULL
		ORDER BY created_at DESC, id`, tenantID, companyID, entityType, entityID))
}

func (r *repo) Count(ctx context.Context, tenantID, companyID, entityType string, entityIDs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(entityIDs) == 0 {
		return out, nil
	}
	rows, err := r.Querier(ctx).Query(ctx, `SELECT entity_id, count(*) FROM record_attachments
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = ANY($4) AND removed_at IS NULL
		GROUP BY entity_id`, tenantID, companyID, entityType, entityIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (r *repo) Remove(ctx context.Context, tenantID, companyID, id, byID, reason string) (bool, error) {
	tag, err := r.Querier(ctx).Exec(ctx, `UPDATE record_attachments
		SET removed_at = now(), removed_by_id = NULLIF($4, ''), removal_reason = NULLIF($5, ''), updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND removed_at IS NULL AND kind <> 'issued'`,
		tenantID, companyID, id, byID, reason)
	return tag.RowsAffected() == 1, err
}

func (r *repo) DuePurge(ctx context.Context, before time.Time, limit int) ([]types.Attachment, error) {
	return collect(r.Pool.Query(tenant.BypassContext(ctx), `SELECT `+columns+` FROM record_attachments
		WHERE removed_at < $1 AND purged_at IS NULL ORDER BY removed_at LIMIT $2`, before, limit))
}

func (r *repo) MarkPurged(ctx context.Context, tenantID, id string) error {
	_, err := r.Querier(ctx).Exec(ctx, `UPDATE record_attachments SET purged_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND removed_at IS NOT NULL`, tenantID, id)
	return err
}

func (r *repo) UserNames(ctx context.Context, tenantID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.Querier(ctx).Query(ctx, `SELECT id, COALESCE(NULLIF(full_name, ''), email, '') FROM workspace_members
		WHERE tenant_id = $1 AND id::text = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
