package purchasing

import (
	purchasingtypes "github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds purchasing entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc purchasingtypes.Service, rfqs, quotations, requests crud.Service) {
	binder.Register("PurchaseOrder", svc)
	binder.Register("PurchaseOrderItem", svc.PurchaseOrderItems())
	binder.Register(purchasingtypes.EntityRFQ, rfqs)
	binder.Register(purchasingtypes.EntityVendorQuotation, quotations)
	binder.Register(purchasingtypes.EntityPurchaseRequest, requests)
}
