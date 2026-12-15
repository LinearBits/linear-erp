package auth

import (
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds auth entity CRUD services onto the composition-root binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc *Services) {
	if binder == nil {
		binder = crud.DefaultRegistry().Binder()
	}
	binder.Register("User", svc.UserCRUD)
	binder.Register("Role", svc.RoleCRUD)
	binder.Register("UserRole", svc.UserRoleCRUD)
	binder.Register("RoleTemplate", svc.RoleTemplateCRUD)
	binder.Register("UserPreference", svc.UserPreferenceCRUD)
}
