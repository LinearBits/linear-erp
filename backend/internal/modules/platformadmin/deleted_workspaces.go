package platformadmin

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

type tenantRequest struct {
	TenantID string `json:"tenant_id"`
}

type holdErasureRequest struct {
	TenantID string `json:"tenant_id"`
	Hold     bool   `json:"hold"`
	Reason   string `json:"reason"`
}

type deletedWorkspacesResponse struct {
	Workspaces []workspacedata.Deletion `json:"workspaces"`
	// ErasureEnabled says whether this server erases at all
	// (WORKSPACE_ERASURE_ENABLED). Without it a deleted workspace stays.
	ErasureEnabled bool `json:"erasure_enabled"`
	GraceDays      int  `json:"grace_days"`
}

// registerDeletedWorkspaces registers what an operator can do with a deleted
// workspace. None of it erases: the nightly job does, when the server is told
// to, and only after the workspace has been deleted for the whole grace period.
func registerDeletedWorkspaces(registry *functions.Registry, workspaces *workspacedata.Service) {
	functions.RegisterTyped(registry, "getPlatformDeletedWorkspaces",
		platformOnly(func(ctx context.Context, _ struct{}) (any, error) {
			list, err := workspaces.Deletions(ctx)
			return deletedWorkspacesResponse{Workspaces: list, ErasureEnabled: workspaces.ErasureEnabled(), GraceDays: workspaces.GraceDays()}, err
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	// Counts only: what erasing would remove, by table.
	functions.RegisterTyped(registry, "getPlatformDeletedWorkspaceContents",
		platformOnly(func(ctx context.Context, req tenantRequest) (any, error) {
			tenantID, err := tenantIDParam(ctx, req.TenantID)
			if err != nil {
				return nil, err
			}
			return workspaces.Preview(ctx, tenantID)
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "platformRestoreTenant",
		platformOnly(func(ctx context.Context, req tenantRequest) (any, error) {
			tenantID, err := tenantIDParam(ctx, req.TenantID)
			if err != nil {
				return nil, err
			}
			restored, err := workspaces.Restore(ctx, tenantID, tenant.FromContext(ctx).UserID, false)
			if err != nil {
				return nil, err
			}
			workspacedata.ApplyToSessions(ctx, tenantID, false)
			return restored, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)

	functions.RegisterTyped(registry, "platformHoldWorkspaceErasure",
		platformOnly(func(ctx context.Context, req holdErasureRequest) (any, error) {
			tenantID, err := tenantIDParam(ctx, req.TenantID)
			if err != nil {
				return nil, err
			}
			if err := workspaces.Hold(ctx, tenantID, tenant.FromContext(ctx).UserID, req.Hold, req.Reason); err != nil {
				return nil, err
			}
			return map[string]any{"success": true, "on_hold": req.Hold}, nil
		}),
		functions.WithPermission("platform_admin", plugincaps.ActionAdmin),
	)
}
