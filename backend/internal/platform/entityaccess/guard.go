package entityaccess

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CheckSupported refuses an entity name no module registers.
func CheckSupported(entity string) error {
	if entitypolicy.EntitySupportStatePublic(entity) == string(entitypolicy.SupportPlanned) {
		return apperr.NotFoundMsg(fmt.Sprintf("unknown entity %q", entity))
	}
	return nil
}

// CheckPermission checks action on entity's RBAC resource (or one of its
// parent resources) for the caller in ctx. Platform-only entities are refused
// to everyone but a super admin.
func CheckPermission(ctx context.Context, auth plugincaps.AuthorizationPort, entity, action string) error {
	if entitypolicy.IsPlatformOnly(entity) && !tenant.FromContext(ctx).IsSuperAdmin() {
		return apperr.Forbidden("insufficient permissions")
	}
	if plugincaps.CheckEntityPermission(ctx, auth, entity, action) != nil {
		return apperr.Forbidden("insufficient permissions")
	}
	return nil
}

// RequireTenant refuses a non-admin caller without a tenant, whatever the
// entity: a misrouted request must never read across tenants.
func RequireTenant(ctx context.Context) error {
	scope := tenant.FromContext(ctx)
	if !scope.IsSuperAdmin() && !scope.IsSetupAdmin() && strings.TrimSpace(scope.TenantID) == "" {
		return apperr.Forbidden("tenant context required")
	}
	return nil
}

// CheckScope refuses a caller whose tenant, company or customer scope does not
// cover entity.
func CheckScope(ctx context.Context, entity string, write bool) error {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		if write || tenant.CustomerScopeField(entity) == "" {
			return apperr.Forbidden("entity operation outside customer scope")
		}
		if err := scope.RequireCustomer(scope.CustomerID); err != nil {
			return err
		}
	}
	if tenant.AdminRequiresExplicitTenant(scope) {
		return tenant.RequireAdminTenantScope(ctx, entity, write)
	}
	behavior := entitypolicy.GetBehavior(entity)
	if behavior.TenantScoped && strings.TrimSpace(scope.TenantID) == "" {
		return tenant.MissingTenantScopeError(entity)
	}
	if behavior.CompanyScoped && strings.TrimSpace(scope.CompanyID) == "" {
		return tenant.MissingCompanyScopeError(entity)
	}
	return nil
}

// CheckGenericWrite refuses a generic write of an entity whose writes belong to
// its domain service.
func CheckGenericWrite(entity string) error {
	if def, ok := entityregistry.Get(entity); ok && def.ReadOnly {
		return apperr.MethodNotAllowed("generic writes are disabled for " + entity + "; use its domain service")
	}
	return nil
}

// Authorize runs every gate the entity routes put in front of a handler:
// the entity exists, the caller may perform action on it, the caller's scope
// covers it, and a write action is not aimed at a read-only entity.
func Authorize(ctx context.Context, auth plugincaps.AuthorizationPort, entity, action string) error {
	if err := CheckSupported(entity); err != nil {
		return err
	}
	if err := CheckPermission(ctx, auth, entity, action); err != nil {
		return apperr.Forbidden(fmt.Sprintf("not allowed to %s %s", action, entity))
	}
	if err := RequireTenant(ctx); err != nil {
		return err
	}
	write := action != plugincaps.ActionView
	if err := CheckScope(ctx, entity, write); err != nil {
		return err
	}
	if write {
		return CheckGenericWrite(entity)
	}
	return nil
}

// PageSize clamps a requested list page size to the entity's maximum; a
// non-positive request gets the platform default.
func PageSize(entity string, requested int) int {
	if requested <= 0 {
		return pagination.DefaultPageSize
	}
	return min(requested, entitypolicy.MaxListPageSize(entity))
}
