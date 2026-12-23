package erp

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

var _ erpcontract.WorkspaceRecoveryPort = (*Runtime)(nil)

func (r *Runtime) workspaceData() *workspacedata.Service {
	return workspacedata.New(r.app.Config(), r.app.DBPool(), typedrepo.NewTxManager(r.app.DBPool()))
}

// ownedDeletedWorkspaces finds the member's account in each workspace they
// owned that can still be restored, or in tenantID alone when it is set.
func (r *Runtime) ownedDeletedWorkspaces(ctx context.Context, profileID, verifiedEmail, tenantID string) ([]workspaceAccount, error) {
	accounts, err := r.accountsInWorkspaces(ctx, verifiedEmail, tenantID, &profileID, workspaceCanBeRestored)
	if err != nil {
		return nil, err
	}
	owned := accounts[:0]
	for _, account := range accounts {
		role, err := r.workspaceRole(ctx, account.ERPUserID, account.TenantID, "")
		if err != nil {
			return nil, fmt.Errorf("erp workspace role: %w", err)
		}
		if role != nil && tenant.IsTenantAdminRole(role.RoleType) && !tenant.IsPlatformAdminRole(role.RoleType) {
			owned = append(owned, account)
		}
	}
	return owned, nil
}

// DeletedWorkspacesForProfile lists the deleted workspaces the member owned and
// can still restore, the first to run out first.
func (r *Runtime) DeletedWorkspacesForProfile(ctx context.Context, profileID, verifiedEmail string) ([]erpcontract.DeletedWorkspace, error) {
	out := []erpcontract.DeletedWorkspace{}
	owned, err := r.ownedDeletedWorkspaces(ctx, profileID, verifiedEmail, "")
	if err != nil || len(owned) == 0 {
		return out, err
	}
	ids := make([]string, len(owned))
	for i, account := range owned {
		ids[i] = account.TenantID
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT t.id::text, t.name, d.deleted_at, d.erase_after
		  FROM workspace_deletions d JOIN tenants t ON t.id = d.tenant_id
		 WHERE d.tenant_id = ANY($1::uuid[]) AND d.status = 'deleted' AND d.erase_after > now()
		 ORDER BY d.erase_after, t.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("erp deleted workspaces: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ws erpcontract.DeletedWorkspace
		if err := rows.Scan(&ws.TenantID, &ws.TenantName, &ws.DeletedAt, &ws.RestoreUntil); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// RestoreWorkspaceForProfile brings back a deleted workspace of the member's.
func (r *Runtime) RestoreWorkspaceForProfile(ctx context.Context, profileID, verifiedEmail, tenantID string) (*erpcontract.RestoredWorkspace, error) {
	if _, err := uuid.Parse(tenantID); err != nil {
		return nil, erpcontract.ErrDeletedWorkspaceNotFound
	}
	owned, err := r.ownedDeletedWorkspaces(ctx, profileID, verifiedEmail, tenantID)
	if err != nil {
		return nil, err
	}
	if len(owned) == 0 {
		return nil, erpcontract.ErrDeletedWorkspaceNotFound
	}
	restored, err := r.workspaceData().Restore(ctx, tenantID, owned[0].ERPUserID, true)
	if apperr.IsNotFound(err) {
		return nil, erpcontract.ErrDeletedWorkspaceNotFound
	}
	if apperr.IsConflict(err) {
		return nil, &ClientError{Status: http.StatusConflict, Message: errorMessage(err)}
	}
	if err != nil {
		return nil, fmt.Errorf("erp restore workspace: %w", err)
	}
	workspacedata.ApplyToSessions(ctx, tenantID, false)
	return &erpcontract.RestoredWorkspace{TenantID: restored.TenantID, TenantName: restored.Name, LostHost: restored.LostHost}, nil
}

func errorMessage(err error) string {
	var app *apperr.AppError
	if errors.As(err, &app) {
		return app.Message
	}
	return err.Error()
}
