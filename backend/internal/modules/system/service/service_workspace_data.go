package service

import (
	"context"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// requireWorkspaceOwner is the check of everything that touches the whole
// workspace at once. A copy holds every company's pay, bank and customer
// records, so an operator signed in as the owner does not get one either.
func requireWorkspaceOwner(ctx context.Context) (tenant.Scope, error) {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return tenant.Scope{}, err
	}
	if !tenant.IsTenantAdminRole(scope.Role) || tenant.IsPlatformAdminRole(scope.Role) || scope.ImpersonatorID != "" {
		return tenant.Scope{}, apperr.Forbidden("only the workspace owner can take a copy of the workspace")
	}
	return scope, nil
}

type workspaceExportsResponse struct {
	Exports          []workspacedata.Export `json:"exports"`
	RestoreGraceDays int                    `json:"restore_grace_days"`
}

type workspaceExportLinkRequest struct {
	ID string `json:"id"`
}

type workspaceExportLinkResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RegisterWorkspaceDataFunctions registers the owner's full copy of the
// workspace.
func RegisterWorkspaceDataFunctions(registry *functions.Registry, workspaces *workspacedata.Service) {
	functions.RegisterTyped(registry, "requestWorkspaceExport", withTelemetry("requestWorkspaceExport",
		func(ctx context.Context, _ struct{}) (workspacedata.Export, error) {
			scope, err := requireWorkspaceOwner(ctx)
			if err != nil {
				return workspacedata.Export{}, err
			}
			return workspaces.RequestExport(ctx, scope.TenantID, scope.UserID)
		}), functions.WithPermission("settings", plugincaps.ActionConfigure))

	functions.RegisterTyped(registry, "listWorkspaceExports",
		func(ctx context.Context, _ struct{}) (workspaceExportsResponse, error) {
			scope, err := requireWorkspaceOwner(ctx)
			if err != nil {
				return workspaceExportsResponse{}, err
			}
			exports, err := workspaces.Exports(ctx, scope.TenantID)
			return workspaceExportsResponse{Exports: exports, RestoreGraceDays: workspaces.GraceDays()}, err
		}, functions.WithPermission("settings", plugincaps.ActionConfigure), functions.WithReadOnly())

	functions.RegisterTyped(registry, "getWorkspaceExportLink", withTelemetry("getWorkspaceExportLink",
		func(ctx context.Context, req workspaceExportLinkRequest) (workspaceExportLinkResponse, error) {
			scope, err := requireWorkspaceOwner(ctx)
			if err != nil {
				return workspaceExportLinkResponse{}, err
			}
			id := strings.TrimSpace(req.ID)
			if id == "" {
				return workspaceExportLinkResponse{}, apperr.Validation("id is required")
			}
			link, until, err := workspaces.ExportLink(ctx, scope.TenantID, id)
			return workspaceExportLinkResponse{URL: link, ExpiresAt: until}, err
		}), functions.WithPermission("settings", plugincaps.ActionConfigure))
}
