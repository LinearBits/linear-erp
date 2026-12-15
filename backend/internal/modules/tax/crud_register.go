package tax

import (
	taxtypes "github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds tax entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc taxtypes.Service) {
	binder.Register("TaxZone", svc)
	binder.Register("TaxRule", svc.Rules())
	binder.Register("TaxEntry", svc.Entries())
}
