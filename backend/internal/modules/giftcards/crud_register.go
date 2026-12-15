package giftcards

import (
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds giftcards entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc types.Service) {
	binder.Register("GiftCard", svc)
	binder.Register("GiftCardTransaction", svc.Ledgers())
}
