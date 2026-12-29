package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// posApprovalEntityType marks the approval_workflows rows that are POS remote
// approval requests.
const posApprovalEntityType = "POSApproval"

// CreateRemoteApproval inserts a pending POS remote approval request.
func (r *PostgresRepository) CreateRemoteApproval(ctx context.Context, tenantID, companyID string, req types.RemoteApproval) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	raw, err := json.Marshal(req.Payload)
	if err != nil {
		return apperr.Wrap("pos.create_remote_approval", err)
	}
	_, err = r.Querier(ctx).Exec(ctx,
		`INSERT INTO approval_workflows
			(id, tenant_id, company_id, entity_type, entity_id, status, raw_payload, created_by_id, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $1, 'pending', $5::jsonb, $6, $6, now(), now())`,
		req.ID, tenantID, companyID, posApprovalEntityType, string(raw), req.RequesterUserID)
	if err != nil {
		return apperr.Wrap("pos.create_remote_approval", err)
	}
	return crud.PublishCreated(ctx, "ApprovalWorkflow", req.ID, map[string]any{
		"id": req.ID, "tenant_id": tenantID, "company_id": companyID,
		"entity_type": posApprovalEntityType, "entity_id": req.ID,
		"status": "pending", "created_by_id": req.RequesterUserID,
	})
}

// LockRemoteApproval row-locks a POS remote approval request (FOR UPDATE,
// inside the caller's transaction).
func (r *PostgresRepository) LockRemoteApproval(ctx context.Context, tenantID, companyID, id string) (types.RemoteApproval, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return types.RemoteApproval{}, err
	}
	if db.TxFromContext(ctx) == nil {
		return types.RemoteApproval{}, apperr.Internal("LockRemoteApproval requires a transaction", nil)
	}
	var (
		out types.RemoteApproval
		raw []byte
	)
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT id, COALESCE(status, ''), COALESCE(created_by_id, ''), COALESCE(raw_payload, '{}'::jsonb)
		FROM approval_workflows
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND entity_type = $4 AND deleted_at IS NULL
		FOR UPDATE`,
		tenantID, companyID, id, posApprovalEntityType).Scan(&out.ID, &out.Status, &out.RequesterUserID, &raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return types.RemoteApproval{}, apperr.NotFound("ApprovalWorkflow", id)
		}
		return types.RemoteApproval{}, apperr.Wrap("pos.lock_remote_approval", err)
	}
	if err := json.Unmarshal(raw, &out.Payload); err != nil {
		return types.RemoteApproval{}, apperr.Wrap("pos.lock_remote_approval", err)
	}
	return out, nil
}

// UpdateRemoteApproval sets a locked request's status and payload; entry, when
// non-nil, is appended to the approvals history.
func (r *PostgresRepository) UpdateRemoteApproval(ctx context.Context, tenantID, companyID string, req types.RemoteApproval, entry map[string]any) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	raw, err := json.Marshal(req.Payload)
	if err != nil {
		return apperr.Wrap("pos.update_remote_approval", err)
	}
	history := []byte("[]")
	if entry != nil {
		if history, err = json.Marshal([]map[string]any{entry}); err != nil {
			return apperr.Wrap("pos.update_remote_approval", err)
		}
	}
	tag, err := r.Querier(ctx).Exec(ctx,
		`UPDATE approval_workflows
		SET status = $4, raw_payload = $5::jsonb, approvals = COALESCE(approvals, '[]'::jsonb) || $6::jsonb,
			updated_at = now(), version = version + 1
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND entity_type = $7 AND deleted_at IS NULL`,
		tenantID, companyID, req.ID, req.Status, string(raw), string(history), posApprovalEntityType)
	if err != nil {
		return apperr.Wrap("pos.update_remote_approval", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("ApprovalWorkflow", req.ID)
	}
	return crud.PublishStatusChange(ctx, "ApprovalWorkflow", req.ID, nil, map[string]any{
		"id": req.ID, "tenant_id": tenantID, "company_id": companyID,
		"entity_type": posApprovalEntityType, "entity_id": req.ID, "status": req.Status,
	})
}
