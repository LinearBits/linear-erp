package promotions

import (
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds the Promotion CRUD service onto the
// composition-root EntityCRUD binder (or the process-wide registry when binder
// is nil).
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc crud.Service) {
	binder.Register("Promotion", svc)
}
