package loyalty

import (
	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds loyalty entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc loyaltytypes.Service) {
	binder.Register("LoyaltyAccount", svc)
	binder.Register("LoyaltyLedger", svc.Ledgers())
}
