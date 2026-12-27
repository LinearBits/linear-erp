package functions

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
)

func registerRoleFunctions(registry *functions.Registry, d Deps) {
	functions.RegisterTyped(
		registry,
		"listUserAccessSummaries",
		func(ctx context.Context, req types.UserAccessSummaryRequest) (any, error) {
			return d.RBAC.ListUserAccessSummaries(ctx, req)
		},
		functions.WithPermission("userrole", platformauth.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"listRoleAssignments",
		func(ctx context.Context, req types.RoleAssignmentDirectoryRequest) (any, error) {
			return d.RBAC.ListRoleAssignments(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"getUserRoles",
		func(ctx context.Context, req types.GetUserRolesRequest) (any, error) {
			req.UserID = stringutil.FirstNonEmpty(req.UserID, req.UserIDAlt)
			return d.RBAC.GetUserRoles(ctx, req)
		},
		functions.WithPermission("employee", platformauth.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"bulkUpdateUserRoles",
		func(ctx context.Context, req types.BulkUpdateUserRolesRequest) (any, error) {
			for i := range req.Updates {
				if req.Updates[i].Role == "" {
					req.Updates[i].Role = req.Updates[i].RoleType
				}
			}
			return d.RBAC.BulkUpdateUserRoles(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
	)

	functions.RegisterTyped(
		registry,
		"assignUserRole",
		func(ctx context.Context, payload assignUserRolePayload) (any, error) {
			targetUserID, err := access.RequireManagedUserTarget(ctx, payload.UserID)
			if err != nil {
				return nil, err
			}
			resp, err := d.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
				UserID:       targetUserID,
				RoleType:     payload.RoleType,
				RoleID:       payload.RoleID,
				TenantID:     payload.TenantID,
				CompanyID:    payload.CompanyID,
				Scope:        payload.Scope,
				IsActive:     payload.IsActive,
				IsDefault:    payload.IsDefault,
				Status:       payload.Status,
				ApprovalNote: payload.ApprovalNote,
				ValidFrom:    payload.ValidFrom,
				ExpiresAt:    payload.ExpiresAt,
				WarehouseIDs: payload.WarehouseIDs,
			})
			if err != nil {
				return nil, err
			}
			return resp, nil
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
	)

	functions.RegisterTyped(
		registry,
		"assignUserRoles",
		func(ctx context.Context, req types.AssignUserRolesRequest) (any, error) {
			for i := range req.Assignments {
				targetUserID, err := access.RequireManagedUserTarget(ctx, req.Assignments[i].UserID)
				if err != nil {
					return nil, err
				}
				req.Assignments[i].UserID = targetUserID
			}
			return d.RBAC.AssignUserRoles(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
	)

	functions.RegisterTyped(
		registry,
		"updateUserRoleAssignment",
		func(ctx context.Context, req types.UpdateUserRoleAssignmentRequest) (any, error) {
			return d.RBAC.UpdateUserRoleAssignment(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
	)

	functions.RegisterTyped(
		registry,
		"revokeUserRole",
		func(ctx context.Context, req types.RevokeUserRoleRequest) (any, error) {
			return d.RBAC.RevokeUserRole(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
		functions.WithLifecycle(functions.Lifecycle{Entity: "userRole", Verb: "revoke", IDKey: "assignment_id"}),
	)

	functions.RegisterTyped(
		registry,
		"revokeUserRoles",
		func(ctx context.Context, req types.RevokeUserRolesRequest) (any, error) {
			return d.RBAC.RevokeUserRoles(ctx, req)
		},
		functions.WithPermission("accesscontrol", platformauth.ActionManage),
	)

	functions.RegisterTyped(
		registry,
		"getUserCompanies",
		func(ctx context.Context, data getUserCompaniesPayload) (any, error) {
			targetUserID, err := access.RequireReadableUserTarget(ctx, strings.TrimSpace(data.UserID))
			if err != nil {
				return nil, err
			}
			access, err := d.Users.GetUserCompanies(ctx, targetUserID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"companies": access}, nil
		},
		// The company switcher reads the caller's own; others need user:view.
		functions.WithAllowAll(),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(registry, "approveRoleChange", func(ctx context.Context, req struct {
		UserID   string `json:"user_id"`
		FromRole string `json:"from_role"`
		ToRole   string `json:"to_role"`
		TenantID string `json:"tenant_id"`
	}) (any, error) {
		targetUserID, err := access.RequireManagedUserTarget(ctx, req.UserID)
		if err != nil {
			return nil, err
		}
		return d.RBAC.ChangeUserRole(ctx, targetUserID, req.FromRole, req.ToRole, req.TenantID)
	}, functions.WithPermission("accesscontrol", platformauth.ActionManage))
}
