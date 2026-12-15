package purchasing

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewPurchasingLookupPort resolves purchase orders and goods receipts via CRUD.
func NewPurchasingLookupPort(crud plugincaps.CRUDPort) plugincaps.PurchasingLookupPort {
	return plugincaps.NewCRUDPurchasingLookup(crud)
}
