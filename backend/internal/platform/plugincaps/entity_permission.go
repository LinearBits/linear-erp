package plugincaps

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// CheckEntityPermission checks action on entity's own RBAC resource, then on
// its parent resources (entitypolicy.ParentPermissionResources), so the
// generic entity API and exports authorize an entity the same way.
//
// Intermediate denials (own resource missing, parent also missing) are probed
// silently so a successful parent fallback does not leave a permission_denied
// audit row, and a real refusal audits once against the entity resource.
func CheckEntityPermission(ctx context.Context, authz AuthorizationPort, entity, action string) error {
	probe := WithSilentPermissionCheck(ctx)
	if authz.CheckPermission(probe, entity, action) == nil {
		return nil
	}
	for _, resource := range entitypolicy.ParentPermissionResources(entity) {
		if authz.CheckPermission(probe, resource, action) == nil {
			return nil
		}
	}
	return authz.CheckPermission(ctx, entity, action)
}
