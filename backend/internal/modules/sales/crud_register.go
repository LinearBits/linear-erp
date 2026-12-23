package sales

import (
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds sales entity CRUD services onto the composition-root
// EntityCRUD binder. Prefer the
// injected binder so tests can isolate registration from the global default.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Sale", svc)
	binder.Register("PriceList", svc.PriceLists())
	binder.Register("ReceiptTemplate", svc.ReceiptTemplates())
	binder.Register("Coupon", svc.Coupons())
	binder.Register("SaleItem", svc.SaleItems())
	binder.Register("SalePromotionClaim", svc.SalePromotionClaims())
	binder.Register("CouponRedemption", svc.CouponRedemptions())
	binder.Register("Receipt", svc.SaleReceipts())
	binder.Register("Quotation", svc.Quotations())
	binder.Register("SalesOrder", svc.SalesOrders())
	binder.Register("SalesDelivery", svc.SalesDeliveries())
	binder.Register("ParkedOrder", svc.ParkedOrders())
}
