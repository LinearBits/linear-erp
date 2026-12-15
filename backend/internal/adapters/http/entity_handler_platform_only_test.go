package http

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// tenant_admin's "*" wildcard satisfies every RBAC resource, so a PlatformOnly
// entity must be refused to it even though RBAC alone would allow the call.
func TestEntityHandler_CheckPermission_PlatformOnlyEntity(t *testing.T) {
	const entity = "PlatformOnlyCheckTestEntity"
	entitypolicy.Register(entity, entitypolicy.Behavior{Global: true, PlatformOnly: true})
	t.Cleanup(func() { entitypolicy.Unregister(entity) })
	h := &EntityHandler{auth: testPlatformAuthPort{}}

	for _, action := range []string{plugincaps.ActionView, plugincaps.ActionCreate, plugincaps.ActionEdit, plugincaps.ActionDelete} {
		if h.checkPermission(entityPermissionRequest("tenant_admin"), entity, action) {
			t.Errorf("tenant_admin must not %s a platform-only entity", action)
		}
		if h.checkPermission(entityPermissionRequest("company_admin"), entity, action) {
			t.Errorf("company_admin must not %s a platform-only entity", action)
		}
		if !h.checkPermission(entityPermissionRequest("platform_admin"), entity, action) {
			t.Errorf("platform_admin should %s a platform-only entity", action)
		}
	}
}
