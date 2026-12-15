package functions

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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

	functions.RegisterTyped(
		registry,
		"checkRoleSwitchRateLimit",
		func(ctx context.Context, req types.CheckRoleSwitchRateLimitRequest) (any, error) {
			// The limit is the caller's own: a user_id from the payload would let
			// one account spend, or dodge, another's.
			req.UserID = tenant.FromContext(ctx).UserID
			return d.RBAC.CheckRoleSwitchRateLimit(ctx, req)
		},
		functions.WithAllowAll(),
	)

	// validateRoleSwitch answers whether the caller's own session could switch
	// to to_role now: the same rate limit and held-role check switch-role
	// applies, without issuing a token.
	functions.RegisterTyped(registry, "validateRoleSwitch", func(ctx context.Context, req struct {
		UserID    string `json:"user_id"`
		FromRole  string `json:"from_role"`
		ToRole    string `json:"to_role"`
		TenantID  string `json:"tenant_id"`
		CompanyID string `json:"company_id"`
	}) (any, error) {
		scope := tenant.FromContext(ctx)
		toRole := strings.TrimSpace(req.ToRole)
		rateResult, err := d.RBAC.CheckRoleSwitchRateLimit(ctx, types.CheckRoleSwitchRateLimitRequest{UserID: scope.UserID})
		if err != nil {
			return nil, err
		}
		var held map[string]any
		if toRole != "" {
			held, err = d.RBAC.FindActiveUserRole(
				tenant.ContextForOwnRoleRowsLookup(ctx, scope), scope.UserID, scope.TenantID, scope.CompanyID, toRole,
			)
			if err != nil {
				return nil, err
			}
		}
		out := map[string]any{
			"allowed":    held != nil,
			"from_role":  req.FromRole,
			"to_role":    toRole,
			"rate_check": rateResult,
		}
		if held == nil {
			out["reason"] = "role_not_assigned"
		}
		return out, nil
	}, functions.WithAllowAll())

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
		return d.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
			UserID:   targetUserID,
			RoleType: req.ToRole,
			TenantID: req.TenantID,
		})
	}, functions.WithPermission("accesscontrol", platformauth.ActionManage))
}
