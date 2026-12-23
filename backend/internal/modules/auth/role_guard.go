package auth

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/rbac"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// grantFields are written by createCustomRole and updateCustomRolePermissions,
// which check them. A generic save may still set the name.
var grantFields = []string{
	"permissions", "is_system_role", "is_system", "page_access", "module_access", "restrictions",
	"data_scope", "field_permissions",
}

func newRoleService(deps pluginkit.ServiceDeps) *crud.BaseService[types.Role] {
	cfg := crud.EntityConfigFor("Role", "auth")
	cfg.NormalizeCreate = func(context.Context, map[string]any) error {
		return apperr.Forbidden("createCustomRole creates a role")
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := rejectRoleGrantFields(data); err != nil {
			return err
		}
		return requireRoleManageable(ctx, deps.CRUD, id)
	}
	// Runs in the archive or restore transaction: a refusal undoes the write.
	cfg.AfterLifecycle = func(ctx context.Context, _ string, _ string, row map[string]any) error {
		return rbac.RequireRoleManageable(ctx, row)
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return apperr.Forbidden("deleteCustomRole deletes a role")
	}
	return crud.NewBaseServiceFromDeps[types.Role](cfg, deps)
}

// requireRoleManageable reads the stored role and holds the caller to
// rbac.RequireRoleManageable.
func requireRoleManageable(ctx context.Context, repo plugincaps.CRUDPort, id string) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	if repo == nil {
		return apperr.ServiceUnavailable("roles cannot be changed right now")
	}
	role, err := repo.Get(ctx, "Role", id)
	if err != nil {
		return err
	}
	return rbac.RequireRoleManageable(ctx, role)
}

func rejectRoleGrantFields(data map[string]any) error {
	for _, field := range grantFields {
		if _, ok := data[field]; ok {
			return apperr.Forbidden("a role's permissions are granted by createCustomRole and updateCustomRolePermissions")
		}
	}
	return nil
}
