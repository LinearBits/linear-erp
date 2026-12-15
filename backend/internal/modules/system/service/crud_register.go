package service

import (
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds system entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc types.Service) {
	binder.Register("AuditLog", svc)
}
