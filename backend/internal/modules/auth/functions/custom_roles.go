package functions

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

func registerCustomRoleFunctions(registry *functions.Registry, d Deps) {
	functions.RegisterTyped(
		registry,
		"createCustomRole",
		func(ctx context.Context, req types.CreateCustomRoleRequest) (any, error) {
			return d.RBAC.CreateCustomRole(ctx, req)
		},
		functions.WithPermission("role", platformauth.ActionCreate),
	)

	functions.RegisterTyped(
		registry,
		"updateCustomRolePermissions",
		func(ctx context.Context, req types.UpdateCustomRolePermissionsRequest) (any, error) {
			return d.RBAC.UpdateCustomRolePermissions(ctx, req)
		},
		functions.WithPermission("role", platformauth.ActionEdit),
	)

	functions.RegisterTyped(registry, "getCustomRolePermissions", func(ctx context.Context, req struct {
		RoleID string `json:"role_id"`
	},
	) (any, error) {
		return d.RBAC.GetCustomRolePermissions(ctx, req.RoleID)
	}, functions.WithPermission("role", platformauth.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(registry, "listBuiltInRoles", func(ctx context.Context, _ struct{}) (any, error) {
		return d.RBAC.ListBuiltInRoles(ctx)
	}, functions.WithPermission("role", platformauth.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(registry, "deleteCustomRole", func(ctx context.Context, req struct {
		RoleID string `json:"role_id"`
	},
	) (any, error) {
		return nil, d.RBAC.DeleteCustomRole(ctx, req.RoleID)
	}, functions.WithPermission("role", platformauth.ActionDelete))
}
